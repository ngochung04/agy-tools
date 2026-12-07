package cdp

import (
	"bufio"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestTargetFilteringAndLoopbackGuard(t *testing.T) {
	if err := AssertLoopbackHost("192.168.1.5"); err == nil {
		t.Fatal("expected non-loopback host to be rejected")
	}
	if err := AssertLoopbackHost("127.0.0.1"); err != nil {
		t.Fatalf("expected loopback ok: %v", err)
	}

	if IsWorkbenchTarget(Target{Type: "page", URL: "devtools://devtools/bundled/inspector.html", WebSocketDebuggerURL: "ws://127.0.0.1:9229/1"}) {
		t.Fatal("devtools target must be filtered out")
	}
	if !IsWorkbenchTarget(Target{Type: "page", URL: "https://127.0.0.1:34111/c/1234", WebSocketDebuggerURL: "ws://127.0.0.1:9229/1"}) {
		t.Fatal("workbench target must pass")
	}
}

func TestCdpSessionWebSocketRPCAndEvents(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hj, ok := w.(http.Hijacker)
		if !ok {
			t.Error("hijack unsupported")
			return
		}
		conn, brw, err := hj.Hijack()
		if err != nil {
			return
		}
		defer conn.Close()

		secKey := r.Header.Get("Sec-WebSocket-Key")
		h := sha1.Sum([]byte(secKey + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
		accept := base64.StdEncoding.EncodeToString(h[:])
		_, _ = io.WriteString(conn, fmt.Sprintf("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: %s\r\n\r\n", accept))

		writeServerText := func(b []byte) {
			hdr := []byte{0x81}
			if len(b) < 126 {
				hdr = append(hdr, byte(len(b)))
			} else {
				hdr = append(hdr, 126, byte(len(b)>>8), byte(len(b)))
			}
			_, _ = conn.Write(append(hdr, b...))
		}

		// Send an event first
		writeServerText([]byte(`{"method":"Runtime.bindingCalled","params":{"name":"__agyNotify"}}`))

		// Read one client masked frame and reply
		br := bufio.NewReader(brw)
		var hdr [2]byte
		if _, err := io.ReadFull(br, hdr[:]); err != nil {
			return
		}
		length := int(hdr[1] & 0x7f)
		if length == 126 {
			var ext [2]byte
			_, _ = io.ReadFull(br, ext[:])
			length = int(binary.BigEndian.Uint16(ext[:]))
		}
		var mask [4]byte
		_, _ = io.ReadFull(br, mask[:])
		payload := make([]byte, length)
		_, _ = io.ReadFull(br, payload)
		for i := range payload {
			payload[i] ^= mask[i&3]
		}
		var req struct {
			ID int64 `json:"id"`
		}
		_ = json.Unmarshal(payload, &req)
		resp := fmt.Sprintf(`{"id":%d,"result":{"result":{"value":42}}}`, req.ID)
		writeServerText([]byte(resp))
		time.Sleep(50 * time.Millisecond)
	}))
	defer srv.Close()

	wsURL := "ws://" + strings.TrimPrefix(srv.URL, "http://") + "/devtools/page/1"
	s := NewSession(2 * time.Second)
	defer s.Close()

	eventCh := make(chan string, 1)
	s.OnEvent("Runtime.bindingCalled", func(params json.RawMessage) {
		eventCh <- string(params)
	})

	if err := s.Connect(wsURL); err != nil {
		t.Fatalf("connect failed: %v", err)
	}
	val, err := s.Evaluate("40+2", true)
	if err != nil {
		t.Fatalf("evaluate failed: %v", err)
	}
	if string(val) != "42" {
		t.Fatalf("expected 42, got %s", string(val))
	}
	select {
	case ev := <-eventCh:
		if !strings.Contains(ev, "__agyNotify") {
			t.Fatalf("unexpected event: %s", ev)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for CDP event")
	}

	// Ensure unused import net is not needed; verify loopback address parsing
	if host, _, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://")); AssertLoopbackHost(host) != nil {
		t.Fatalf("unexpected non-loopback test server %s", host)
	}
}

func TestDiscoverTargetsPureTCP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/json" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `[
			{"id":"1","type":"page","url":"devtools://inspector","webSocketDebuggerUrl":"ws://127.0.0.1:9229/1"},
			{"id":"2","type":"page","url":"https://127.0.0.1:34111/c/abc","webSocketDebuggerUrl":"ws://127.0.0.1:9229/2"}
		]`)
	}))
	defer srv.Close()

	_, portStr, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	var port int
	_, _ = fmt.Sscanf(portStr, "%d", &port)
	targets, err := DiscoverTargets("127.0.0.1", port, 2*time.Second)
	if err != nil {
		t.Fatalf("DiscoverTargets failed: %v", err)
	}
	if len(targets) != 1 || targets[0].ID != "2" {
		t.Fatalf("expected 1 workbench target (id=2), got %+v", targets)
	}
}
