package daemon

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"sort"
	"strconv"
	"strings"
	"time"

	"agy-composer/internal/cdp"
	"agy-composer/internal/transcript"
)

type lsTrajectoriesResp struct {
	TrajectorySummaries map[string]struct {
		Status         string `json:"status"`
		TrajectoryType string `json:"trajectoryType"`
		Annotations    struct {
			SideQuestionCascadeIDs []string `json:"sideQuestionCascadeIds"`
		} `json:"annotations"`
	} `json:"trajectorySummaries"`
}

func readLSChunkedBody(br *bufio.Reader) ([]byte, error) {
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
		if n < 0 || n > 8*1024*1024 {
			return nil, errors.New("chunk size out of range")
		}
		if _, err := io.CopyN(&out, br, n); err != nil {
			return nil, err
		}
		if _, err := br.ReadString('\n'); err != nil {
			return nil, err
		}
	}
}

func postLSRPC(lsAddr, csrfToken, path string, timeout time.Duration) ([]byte, error) {
	lsAddr = strings.TrimSpace(lsAddr)
	if lsAddr == "" {
		return nil, errors.New("empty ls address")
	}
	host, port, err := net.SplitHostPort(lsAddr)
	if err != nil {
		return nil, err
	}
	if err := cdp.AssertLoopbackHost(host); err != nil {
		return nil, err
	}
	if timeout <= 0 {
		timeout = 1500 * time.Millisecond
	}
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, port), timeout)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))

	body := "{}"
	req := fmt.Sprintf(
		"POST %s HTTP/1.1\r\nHost: %s\r\nContent-Type: application/json\r\nx-codeium-csrf-token: %s\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s",
		path, lsAddr, csrfToken, len(body), body,
	)
	if _, err := conn.Write([]byte(req)); err != nil {
		return nil, err
	}

	br := bufio.NewReaderSize(conn, 8192)
	statusLine, err := br.ReadString('\n')
	if err != nil {
		return nil, err
	}
	if !strings.Contains(statusLine, " 200 ") {
		return nil, fmt.Errorf("LS RPC HTTP %s", strings.TrimSpace(statusLine))
	}

	chunked := false
	contentLen := -1
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			return nil, err
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			break
		}
		k, v, ok := strings.Cut(trimmed, ":")
		if !ok {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "transfer-encoding":
			if strings.Contains(strings.ToLower(v), "chunked") {
				chunked = true
			}
		case "content-length":
			if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n >= 0 {
				contentLen = n
			}
		}
	}

	if chunked {
		return readLSChunkedBody(br)
	}
	if contentLen >= 0 {
		if contentLen > 8*1024*1024 {
			return nil, errors.New("LS RPC response too large")
		}
		buf := make([]byte, contentLen)
		if _, err := io.ReadFull(br, buf); err != nil {
			return nil, err
		}
		return buf, nil
	}
	return io.ReadAll(io.LimitReader(br, 8*1024*1024))
}

func parseRunningSideParentIDs(raw []byte, summariesDBPath string) []string {
	var resp lsTrajectoriesResp
	if err := json.Unmarshal(raw, &resp); err != nil || len(resp.TrajectorySummaries) == 0 {
		return nil
	}

	sideToParent := map[string]string{}
	for pid, sum := range resp.TrajectorySummaries {
		for _, sid := range sum.Annotations.SideQuestionCascadeIDs {
			if sid != "" {
				sideToParent[sid] = pid
			}
		}
	}

	parentSet := map[string]struct{}{}
	for id, sum := range resp.TrajectorySummaries {
		if sum.TrajectoryType != "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION" {
			continue
		}
		if sum.Status != "CASCADE_RUN_STATUS_RUNNING" && sum.Status != "CASCADE_RUN_STATUS_BUSY" {
			continue
		}
		pid := sideToParent[id]
		if pid == "" && summariesDBPath != "" {
			pid = transcript.FindParentConversation(id, summariesDBPath)
		}
		if pid != "" {
			parentSet[pid] = struct{}{}
		}
	}

	if len(parentSet) == 0 {
		return nil
	}
	out := make([]string, 0, len(parentSet))
	for pid := range parentSet {
		out = append(out, pid)
	}
	sort.Strings(out)
	return out
}

func QueryRunningSideParentIDs(lsAddr, csrfToken, summariesDBPath string) []string {
	if lsAddr == "" {
		return nil
	}
	raw, err := postLSRPC(
		lsAddr,
		csrfToken,
		"/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories",
		1200*time.Millisecond,
	)
	if err != nil {
		return nil
	}
	return parseRunningSideParentIDs(raw, summariesDBPath)
}
