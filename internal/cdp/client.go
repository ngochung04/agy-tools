package cdp

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var ignoredURLPrefixes = []string{
	"devtools://",
	"chrome-extension://",
	"chrome://",
	"vscode-webview://",
	"about:",
	"blob:",
	"data:",
}

type Target struct {
	ID                   string `json:"id"`
	Type                 string `json:"type"`
	Title                string `json:"title"`
	URL                  string `json:"url"`
	WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
}

func AssertLoopbackHost(host string) error {
	h := strings.ToLower(strings.TrimSpace(host))
	if h != "127.0.0.1" && h != "localhost" && h != "::1" {
		return fmt.Errorf("CDP host must be loopback (127.0.0.1 / localhost); got %q", host)
	}
	return nil
}

func IsWorkbenchTarget(t Target) bool {
	if t.Type != "page" || t.WebSocketDebuggerURL == "" {
		return false
	}
	u := strings.ToLower(strings.TrimSpace(t.URL))
	if u == "" {
		return false
	}
	for _, pref := range ignoredURLPrefixes {
		if strings.HasPrefix(u, pref) {
			return false
		}
	}
	return true
}

func readChunkedBody(br *bufio.Reader) ([]byte, error) {
	var out bytes.Buffer
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			return nil, err
		}
		sizeStr, _, _ := strings.Cut(strings.TrimSpace(line), ";")
		n, err := strconv.ParseInt(strings.TrimSpace(sizeStr), 16, 64)
		if err != nil {
			return nil, err
		}
		if n == 0 {
			return out.Bytes(), nil
		}
		if n < 0 || n > 16*1024*1024 {
			return nil, errors.New("chunk size out of range")
		}
		if _, err := io.CopyN(&out, br, n); err != nil {
			return nil, err
		}
		// Consume trailing CRLF after chunk data
		if _, err := br.ReadString('\n'); err != nil {
			return nil, err
		}
	}
}

func DiscoverTargets(host string, port int, timeout time.Duration) ([]Target, error) {
	if host == "" {
		host = "127.0.0.1"
	}
	if err := AssertLoopbackHost(host); err != nil {
		return nil, err
	}
	if timeout <= 0 {
		timeout = 2 * time.Second
	}

	addr := net.JoinHostPort(host, strconv.Itoa(port))
	conn, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))

	req := fmt.Sprintf("GET /json HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", addr)
	if _, err := io.WriteString(conn, req); err != nil {
		return nil, err
	}

	br := bufio.NewReaderSize(conn, 16*1024)
	statusLine, err := br.ReadString('\n')
	if err != nil {
		return nil, err
	}
	if !strings.Contains(statusLine, " 200 ") {
		return nil, fmt.Errorf("CDP /json returned: %s", strings.TrimSpace(statusLine))
	}

	contentLength := int64(-1)
	chunked := false
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			return nil, err
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			break
		}
		if k, v, ok := strings.Cut(trimmed, ":"); ok {
			lk := strings.ToLower(strings.TrimSpace(k))
			lv := strings.TrimSpace(v)
			if lk == "content-length" {
				if n, perr := strconv.ParseInt(lv, 10, 64); perr == nil && n >= 0 {
					contentLength = n
				}
			} else if lk == "transfer-encoding" && strings.Contains(strings.ToLower(lv), "chunked") {
				chunked = true
			}
		}
	}

	var body []byte
	if chunked {
		body, err = readChunkedBody(br)
	} else if contentLength >= 0 {
		if contentLength > 16*1024*1024 {
			return nil, errors.New("CDP /json body exceeds 16MB safety limit")
		}
		body = make([]byte, contentLength)
		_, err = io.ReadFull(br, body)
	} else {
		body, err = io.ReadAll(io.LimitReader(br, 16*1024*1024))
	}
	if err != nil {
		return nil, err
	}

	var all []Target
	if err := json.Unmarshal(body, &all); err != nil {
		return nil, err
	}
	var out []Target
	for _, t := range all {
		if IsWorkbenchTarget(t) {
			out = append(out, t)
		}
	}
	return out, nil
}

// Session is the CDP session interface (implemented by CdpSession and mocks in tests).
type Session interface {
	Connect(wsURL string) error
	IsOpen() bool
	Send(method string, params any, timeout time.Duration) (json.RawMessage, error)
	Evaluate(expression string, returnByValue bool) (json.RawMessage, error)
	OnEvent(method string, handler func(params json.RawMessage))
	OnClose(handler func())
	Close()
}

type pendingReq struct {
	ch chan rpcResult
}

type rpcResult struct {
	res json.RawMessage
	err error
}

// CdpSession is a zero-dependency RFC 6455 loopback WebSocket CDP JSON-RPC client.
type CdpSession struct {
	defaultTimeout time.Duration

	mu        sync.Mutex
	writeMu   sync.Mutex
	conn      net.Conn
	br        *bufio.Reader
	open      bool
	nextID    atomic.Int64
	pending   map[int64]*pendingReq
	listeners map[string][]func(json.RawMessage)
	onClose   []func()
}

func NewSession(timeout time.Duration) *CdpSession {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return &CdpSession{
		defaultTimeout: timeout,
		pending:        map[int64]*pendingReq{},
		listeners:      map[string][]func(json.RawMessage){},
	}
}

func (s *CdpSession) IsOpen() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.open
}

func (s *CdpSession) Connect(wsURL string) error {
	u, err := url.Parse(wsURL)
	if err != nil {
		return err
	}
	if err := AssertLoopbackHost(u.Hostname()); err != nil {
		return err
	}
	addr := u.Host
	if u.Port() == "" {
		addr = net.JoinHostPort(u.Hostname(), "80")
	}

	conn, err := net.DialTimeout("tcp", addr, s.defaultTimeout)
	if err != nil {
		return err
	}

	var keyBytes [16]byte
	if _, err := rand.Read(keyBytes[:]); err != nil {
		_ = conn.Close()
		return err
	}
	secKey := base64.StdEncoding.EncodeToString(keyBytes[:])

	path := u.RequestURI()
	if path == "" {
		path = "/"
	}
	reqStr := fmt.Sprintf(
		"GET %s HTTP/1.1\r\nHost: %s\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: %s\r\nSec-WebSocket-Version: 13\r\n\r\n",
		path, u.Host, secKey,
	)
	_ = conn.SetDeadline(time.Now().Add(s.defaultTimeout))
	if _, err := io.WriteString(conn, reqStr); err != nil {
		_ = conn.Close()
		return err
	}

	br := bufio.NewReaderSize(conn, 64*1024)
	statusLine, err := br.ReadString('\n')
	if err != nil || !strings.Contains(statusLine, "101") {
		_ = conn.Close()
		return fmt.Errorf("websocket handshake failed: %s (%v)", strings.TrimSpace(statusLine), err)
	}
	var acceptHdr string
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			_ = conn.Close()
			return err
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			break
		}
		if k, v, ok := strings.Cut(trimmed, ":"); ok && strings.EqualFold(strings.TrimSpace(k), "Sec-WebSocket-Accept") {
			acceptHdr = strings.TrimSpace(v)
		}
	}
	h := sha1.Sum([]byte(secKey + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	expectedAccept := base64.StdEncoding.EncodeToString(h[:])
	if acceptHdr != expectedAccept {
		_ = conn.Close()
		return fmt.Errorf("websocket Sec-WebSocket-Accept mismatch")
	}
	_ = conn.SetDeadline(time.Time{})

	s.mu.Lock()
	s.conn = conn
	s.br = br
	s.open = true
	s.mu.Unlock()

	go s.readLoop()
	return nil
}

func (s *CdpSession) writeFrame(opcode byte, payload []byte) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	s.mu.Lock()
	conn := s.conn
	open := s.open
	s.mu.Unlock()
	if !open || conn == nil {
		return errors.New("CDP session is not open")
	}

	var hdr [14]byte
	hdr[0] = 0x80 | (opcode & 0x0f)
	n := len(payload)
	hdrLen := 2
	if n < 126 {
		hdr[1] = 0x80 | byte(n)
	} else if n <= 65535 {
		hdr[1] = 0x80 | 126
		binary.BigEndian.PutUint16(hdr[2:4], uint16(n))
		hdrLen = 4
	} else {
		hdr[1] = 0x80 | 127
		binary.BigEndian.PutUint64(hdr[2:10], uint64(n))
		hdrLen = 10
	}

	var mask [4]byte
	_, _ = rand.Read(mask[:])
	copy(hdr[hdrLen:hdrLen+4], mask[:])
	hdrLen += 4

	if _, err := conn.Write(hdr[:hdrLen]); err != nil {
		return err
	}
	if n == 0 {
		return nil
	}

	// Mask in reusable 64 KB chunks so even a 20 MB Fetch.fulfillRequest avoids doubling peak RAM
	const chunkSz = 64 * 1024
	buf := make([]byte, min(n, chunkSz))
	for off := 0; off < n; off += chunkSz {
		end := min(off+chunkSz, n)
		seg := buf[:end-off]
		for i := off; i < end; i++ {
			seg[i-off] = payload[i] ^ mask[i&3]
		}
		if _, err := conn.Write(seg); err != nil {
			return err
		}
	}
	return nil
}

func (s *CdpSession) readFrame() (byte, []byte, error) {
	var msgBuf []byte
	var msgOpcode byte

	for {
		var hdr [2]byte
		if _, err := io.ReadFull(s.br, hdr[:]); err != nil {
			return 0, nil, err
		}
		fin := (hdr[0] & 0x80) != 0
		opcode := hdr[0] & 0x0f
		masked := (hdr[1] & 0x80) != 0
		length := uint64(hdr[1] & 0x7f)

		if length == 126 {
			var ext [2]byte
			if _, err := io.ReadFull(s.br, ext[:]); err != nil {
				return 0, nil, err
			}
			length = uint64(binary.BigEndian.Uint16(ext[:]))
		} else if length == 127 {
			var ext [8]byte
			if _, err := io.ReadFull(s.br, ext[:]); err != nil {
				return 0, nil, err
			}
			length = binary.BigEndian.Uint64(ext[:])
		}

		var mask [4]byte
		if masked {
			if _, err := io.ReadFull(s.br, mask[:]); err != nil {
				return 0, nil, err
			}
		}

		if length > 64*1024*1024 {
			return 0, nil, errors.New("websocket frame exceeds 64MB safety limit")
		}

		payload := make([]byte, length)
		if length > 0 {
			if _, err := io.ReadFull(s.br, payload); err != nil {
				return 0, nil, err
			}
			if masked {
				for i := range payload {
					payload[i] ^= mask[i&3]
				}
			}
		}

		// Handle control frames inline (may interleave fragmented messages)
		if opcode == 0x9 { // Ping -> Pong
			_ = s.writeFrame(0xA, payload)
			continue
		}
		if opcode == 0xA { // Pong
			continue
		}
		if opcode == 0x8 { // Close
			return 0x8, payload, io.EOF
		}

		if opcode != 0 {
			msgOpcode = opcode
		}
		if fin && len(msgBuf) == 0 {
			return msgOpcode, payload, nil
		}
		msgBuf = append(msgBuf, payload...)
		if fin {
			return msgOpcode, msgBuf, nil
		}
	}
}

func (s *CdpSession) readLoop() {
	defer s.handleDisconnect()
	for {
		opcode, data, err := s.readFrame()
		if err != nil {
			return
		}
		if opcode != 0x1 && opcode != 0x2 {
			continue
		}
		var env struct {
			ID     *int64          `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal(data, &env); err != nil {
			continue
		}

		if env.ID != nil {
			s.mu.Lock()
			req := s.pending[*env.ID]
			delete(s.pending, *env.ID)
			s.mu.Unlock()
			if req != nil {
				if env.Error != nil {
					msg := env.Error.Message
					if msg == "" {
						msg = fmt.Sprintf("CDP error %d", env.Error.Code)
					}
					req.ch <- rpcResult{err: errors.New(msg)}
				} else {
					req.ch <- rpcResult{res: env.Result}
				}
			}
		} else if env.Method != "" {
			s.mu.Lock()
			handlers := append([]func(json.RawMessage){}, s.listeners[env.Method]...)
			s.mu.Unlock()
			for _, fn := range handlers {
				fn(env.Params)
			}
		}
	}
}

func (s *CdpSession) handleDisconnect() {
	s.mu.Lock()
	wasOpen := s.open
	s.open = false
	conn := s.conn
	s.conn = nil
	pending := s.pending
	s.pending = map[int64]*pendingReq{}
	closeHandlers := append([]func(){}, s.onClose...)
	s.mu.Unlock()

	if conn != nil {
		_ = conn.Close()
	}
	errClosed := errors.New("CDP session closed")
	for _, req := range pending {
		select {
		case req.ch <- rpcResult{err: errClosed}:
		default:
		}
	}
	if wasOpen {
		for _, fn := range closeHandlers {
			fn()
		}
	}
}

func (s *CdpSession) Send(method string, params any, timeout time.Duration) (json.RawMessage, error) {
	if !s.IsOpen() {
		return nil, errors.New("CDP session is not open")
	}
	if timeout <= 0 {
		timeout = s.defaultTimeout
	}
	id := s.nextID.Add(1)
	if params == nil {
		params = map[string]any{}
	}
	payload, err := json.Marshal(struct {
		ID     int64  `json:"id"`
		Method string `json:"method"`
		Params any    `json:"params"`
	}{
		ID:     id,
		Method: method,
		Params: params,
	})
	if err != nil {
		return nil, err
	}

	req := &pendingReq{ch: make(chan rpcResult, 1)}
	s.mu.Lock()
	if !s.open {
		s.mu.Unlock()
		return nil, errors.New("CDP session is not open")
	}
	s.pending[id] = req
	s.mu.Unlock()

	if err := s.writeFrame(0x1, payload); err != nil {
		s.mu.Lock()
		delete(s.pending, id)
		s.mu.Unlock()
		return nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	select {
	case res := <-req.ch:
		return res.res, res.err
	case <-ctx.Done():
		s.mu.Lock()
		delete(s.pending, id)
		s.mu.Unlock()
		return nil, fmt.Errorf("CDP call timed out: %s", method)
	}
}

func (s *CdpSession) Evaluate(expression string, returnByValue bool) (json.RawMessage, error) {
	raw, err := s.Send("Runtime.evaluate", map[string]any{
		"expression":    expression,
		"returnByValue": returnByValue,
		"awaitPromise":  false,
	}, 0)
	if err != nil {
		return nil, err
	}
	var env struct {
		Result struct {
			Value json.RawMessage `json:"value"`
		} `json:"result"`
		ExceptionDetails *struct {
			Text      string `json:"text"`
			Exception *struct {
				Description string `json:"description"`
			} `json:"exception"`
		} `json:"exceptionDetails"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, err
	}
	if env.ExceptionDetails != nil {
		msg := env.ExceptionDetails.Text
		if env.ExceptionDetails.Exception != nil && env.ExceptionDetails.Exception.Description != "" {
			msg = env.ExceptionDetails.Exception.Description
		}
		if msg == "" {
			msg = "Runtime.evaluate exception"
		}
		return nil, errors.New(msg)
	}
	if returnByValue {
		return env.Result.Value, nil
	}
	return raw, nil
}

func (s *CdpSession) OnEvent(method string, handler func(params json.RawMessage)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.listeners[method] = append(s.listeners[method], handler)
}

func (s *CdpSession) OnClose(handler func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onClose = append(s.onClose, handler)
}

func (s *CdpSession) Close() {
	s.handleDisconnect()
}
