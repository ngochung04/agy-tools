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

type SwarmSummary struct {
	Total   int `json:"total"`
	Running int `json:"running"`
}

type SideQuestionSummary struct {
	ID               string `json:"id"`
	Summary          string `json:"summary,omitempty"`
	Running          bool   `json:"running"`
	StepCount        int    `json:"stepCount,omitempty"`
	LastModifiedTime string `json:"lastModifiedTime,omitempty"`
}

type SidebarActivity struct {
	SideHasParentIDs      []string                         `json:"sideHasParentIds"`
	SideRunningParentIDs  []string                         `json:"sideRunningParentIds"`
	SideQuestionsByParent map[string][]SideQuestionSummary `json:"sideQuestionsByParent,omitempty"`
	SwarmByParent         map[string]SwarmSummary          `json:"swarmByParent"`
	TeamworkByParent      map[string]SwarmSummary          `json:"teamworkByParent,omitempty"`
}

type QuotaBucket struct {
	Window            string   `json:"window"`
	RemainingFraction *float64 `json:"remainingFraction,omitempty"`
	ResetTime         string   `json:"resetTime,omitempty"`
}

type QuotaGroup struct {
	DisplayName string        `json:"displayName"`
	Description string        `json:"description,omitempty"`
	Buckets     []QuotaBucket `json:"buckets"`
}

type lsQuotaSummaryResp struct {
	Response struct {
		Groups []struct {
			DisplayName string `json:"displayName"`
			Description string `json:"description"`
			Buckets     []struct {
				Window            string   `json:"window"`
				RemainingFraction *float64 `json:"remainingFraction"`
				ResetTime         string   `json:"resetTime"`
			} `json:"buckets"`
		} `json:"groups"`
	} `json:"response"`
}

type lsTrajectoriesResp struct {
	TrajectorySummaries map[string]struct {
		Summary          string `json:"summary"`
		StepCount        int    `json:"stepCount"`
		LastModifiedTime string `json:"lastModifiedTime"`
		Status           string `json:"status"`
		NotFullyIdle     bool   `json:"notFullyIdle"`
		Killed           bool   `json:"killed"`
		TrajectoryType   string `json:"trajectoryType"`
		Annotations      struct {
			SideQuestionCascadeIDs []string `json:"sideQuestionCascadeIds"`
		} `json:"annotations"`
		TrajectoryMetadata struct {
			ParentConversationID string `json:"parentConversationId"`
			RootConversationID   string `json:"rootConversationId"`
			SubagentSpec         *struct {
				TypeName string `json:"typeName"`
				Role     string `json:"role"`
			} `json:"subagentSpec"`
		} `json:"trajectoryMetadata"`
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

func isTeamworkWorkerSpec(typeName, _ string) bool {
	tn := strings.ToLower(strings.TrimSpace(typeName))
	return strings.HasPrefix(tn, "teamwork")
}

func isSwarmWorkerSpec(typeName, role string) bool {
	tn := strings.ToLower(strings.TrimSpace(typeName))
	rl := strings.ToLower(strings.TrimSpace(role))
	return tn == "worker" ||
		strings.HasPrefix(rl, "swarm worker")
}

func sortedKeys(set map[string]struct{}) []string {
	if len(set) == 0 {
		return nil
	}
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func parseSidebarActivity(raw []byte, summariesDBPath string) SidebarActivity {
	var resp lsTrajectoriesResp
	if err := json.Unmarshal(raw, &resp); err != nil || len(resp.TrajectorySummaries) == 0 {
		return SidebarActivity{}
	}

	sideToParent := map[string]string{}
	sideHasSet := map[string]struct{}{}
	for pid, sum := range resp.TrajectorySummaries {
		if len(sum.Annotations.SideQuestionCascadeIDs) > 0 {
			sideHasSet[pid] = struct{}{}
			for _, sid := range sum.Annotations.SideQuestionCascadeIDs {
				if sid != "" {
					sideToParent[sid] = pid
				}
			}
		}
	}

	sideRunSet := map[string]struct{}{}
	sideByParent := map[string][]SideQuestionSummary{}
	swarmMap := map[string]SwarmSummary{}
	teamworkMap := map[string]SwarmSummary{}
	for id, sum := range resp.TrajectorySummaries {
		if sum.TrajectoryType == "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION" {
			pid := sideToParent[id]
			if pid == "" {
				pid = strings.TrimSpace(sum.TrajectoryMetadata.ParentConversationID)
			}
			if pid == "" {
				pid = strings.TrimSpace(sum.TrajectoryMetadata.RootConversationID)
			}
			if pid == "" && summariesDBPath != "" {
				pid = transcript.FindParentConversation(id, summariesDBPath)
			}
			if pid != "" && pid != id {
				sideHasSet[pid] = struct{}{}
				running := !sum.Killed && (sum.Status == "CASCADE_RUN_STATUS_RUNNING" || sum.Status == "CASCADE_RUN_STATUS_BUSY")
				if running {
					sideRunSet[pid] = struct{}{}
				}
				if !sum.Killed {
					sideByParent[pid] = append(sideByParent[pid], SideQuestionSummary{
						ID:               id,
						Summary:          strings.TrimSpace(sum.Summary),
						Running:          running,
						StepCount:        sum.StepCount,
						LastModifiedTime: strings.TrimSpace(sum.LastModifiedTime),
					})
				}
			}
			continue
		}

		spec := sum.TrajectoryMetadata.SubagentSpec
		if spec == nil {
			continue
		}
		isTeamwork := isTeamworkWorkerSpec(spec.TypeName, spec.Role)
		isSwarm := !isTeamwork && isSwarmWorkerSpec(spec.TypeName, spec.Role)
		if !isTeamwork && !isSwarm {
			continue
		}
		pid := strings.TrimSpace(sum.TrajectoryMetadata.RootConversationID)
		if pid == "" {
			pid = strings.TrimSpace(sum.TrajectoryMetadata.ParentConversationID)
		}
		if pid == "" && summariesDBPath != "" {
			pid = transcript.FindParentConversation(id, summariesDBPath)
		}
		if pid == "" || pid == id {
			continue
		}
		targetMap := swarmMap
		if isTeamwork {
			targetMap = teamworkMap
		}
		st := targetMap[pid]
		st.Total++
		if !sum.Killed && (sum.Status == "CASCADE_RUN_STATUS_RUNNING" || sum.Status == "CASCADE_RUN_STATUS_BUSY" || sum.NotFullyIdle) {
			st.Running++
		}
		targetMap[pid] = st
	}

	if len(sideByParent) == 0 {
		sideByParent = nil
	} else {
		for pid := range sideByParent {
			list := sideByParent[pid]
			sort.Slice(list, func(i, j int) bool {
				if list[i].LastModifiedTime != list[j].LastModifiedTime {
					return list[i].LastModifiedTime > list[j].LastModifiedTime
				}
				return list[i].ID < list[j].ID
			})
			sideByParent[pid] = list
		}
	}
	if len(swarmMap) == 0 {
		swarmMap = nil
	}
	if len(teamworkMap) == 0 {
		teamworkMap = nil
	}
	return SidebarActivity{
		SideHasParentIDs:      sortedKeys(sideHasSet),
		SideRunningParentIDs:  sortedKeys(sideRunSet),
		SideQuestionsByParent: sideByParent,
		SwarmByParent:         swarmMap,
		TeamworkByParent:      teamworkMap,
	}
}

func parseRunningSideParentIDs(raw []byte, summariesDBPath string) []string {
	return parseSidebarActivity(raw, summariesDBPath).SideRunningParentIDs
}

func QuerySidebarActivity(lsAddr, csrfToken, summariesDBPath string) SidebarActivity {
	if lsAddr == "" {
		return SidebarActivity{}
	}
	raw, err := postLSRPC(
		lsAddr,
		csrfToken,
		"/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories",
		1200*time.Millisecond,
	)
	if err != nil {
		return SidebarActivity{}
	}
	return parseSidebarActivity(raw, summariesDBPath)
}

func QueryRunningSideParentIDs(lsAddr, csrfToken, summariesDBPath string) []string {
	return QuerySidebarActivity(lsAddr, csrfToken, summariesDBPath).SideRunningParentIDs
}

func parseQuotaGroups(raw []byte) ([]QuotaGroup, bool) {
	var resp lsQuotaSummaryResp
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, false
	}
	groups := resp.Response.Groups
	if len(groups) == 0 {
		return nil, false
	}
	out := make([]QuotaGroup, 0, len(groups))
	for _, g := range groups {
		buckets := make([]QuotaBucket, 0, len(g.Buckets))
		for _, b := range g.Buckets {
			w := strings.TrimSpace(b.Window)
			if w == "" {
				continue
			}
			qb := QuotaBucket{
				Window:    w,
				ResetTime: strings.TrimSpace(b.ResetTime),
			}
			if b.RemainingFraction != nil {
				v := *b.RemainingFraction
				qb.RemainingFraction = &v
			}
			buckets = append(buckets, qb)
		}
		if len(buckets) == 0 {
			continue
		}
		out = append(out, QuotaGroup{
			DisplayName: strings.TrimSpace(g.DisplayName),
			Description: strings.TrimSpace(g.Description),
			Buckets:     buckets,
		})
	}
	return out, len(out) > 0
}

func QueryQuotaGroups(lsAddr, csrfToken string) ([]QuotaGroup, bool) {
	if lsAddr == "" {
		return nil, false
	}
	raw, err := postLSRPC(
		lsAddr,
		csrfToken,
		"/exa.language_server_pb.LanguageServerService/RetrieveUserQuotaSummary",
		6*time.Second,
	)
	if err != nil {
		return nil, false
	}
	return parseQuotaGroups(raw)
}
