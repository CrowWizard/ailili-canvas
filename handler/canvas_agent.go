package handler

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/tigerowo/infinite-canvas/service"
)

func canvasAgentPrincipal(w http.ResponseWriter, r *http.Request) (service.CanvasAgentPrincipal, bool) {
	if user, ok := service.UserFromContext(r.Context()); ok && user.ID != "" {
		return service.CanvasAgentPrincipal{UserID: user.ID}, true
	}
	p, ok, e := service.ResolveCanvasAgentGuest(r.Header.Get("X-Agent-Guest-Token"))
	if e != nil || !ok {
		FailWithStatus(w, http.StatusUnauthorized, "请先登录或获取有效临时工作区令牌")
		return p, false
	}
	return p, true
}
func decodeCanvasAgent(w http.ResponseWriter, r *http.Request, value any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 24*1024*1024)
	decoder := json.NewDecoder(r.Body)
	if e := decoder.Decode(value); e != nil {
		FailWithStatus(w, http.StatusBadRequest, "请求数据无效或过大")
		return false
	}
	var extra any
	if e := decoder.Decode(&extra); e != io.EOF {
		FailWithStatus(w, http.StatusBadRequest, "请求必须是单个 JSON 对象")
		return false
	}
	return true
}
func failCanvasAgent(w http.ResponseWriter, e error) {
	if safe, ok := e.(interface{ SafeMessage() string }); ok {
		FailWithStatus(w, http.StatusConflict, safe.SafeMessage())
		return
	}
	FailWithStatus(w, http.StatusBadRequest, e.Error())
}
func CanvasAgentGuest(w http.ResponseWriter, r *http.Request) {
	token, expires, e := service.NewCanvasAgentGuest()
	if e != nil {
		FailWithStatus(w, http.StatusServiceUnavailable, "临时工作区暂不可用")
		return
	}
	OK(w, map[string]any{"token": token, "expiresAt": expires})
}
func CanvasAgentSessions(w http.ResponseWriter, r *http.Request) {
	p, ok := canvasAgentPrincipal(w, r)
	if !ok {
		return
	}
	var local *bool
	if v := r.URL.Query().Get("local"); v != "" {
		b, e := strconv.ParseBool(v)
		if e != nil {
			FailWithStatus(w, http.StatusBadRequest, "local 参数无效")
			return
		}
		local = &b
	}
	xs, e := service.ListCanvasAgentSessionViews(p, r.URL.Query().Get("projectId"), local)
	if e != nil {
		failCanvasAgent(w, e)
		return
	}
	OK(w, xs)
}
func CanvasAgentCreateSession(w http.ResponseWriter, r *http.Request) {
	p, ok := canvasAgentPrincipal(w, r)
	if !ok {
		return
	}
	var body struct {
		ProjectID string `json:"projectId"`
		Local     bool   `json:"local"`
		Title     string `json:"title"`
	}
	if !decodeCanvasAgent(w, r, &body) {
		return
	}
	x, e := service.CreateCanvasAgentSession(p, body.ProjectID, body.Local, body.Title)
	if e != nil {
		failCanvasAgent(w, e)
		return
	}
	OK(w, x)
}
func CanvasAgentRenameSession(w http.ResponseWriter, r *http.Request, id string) {
	p, ok := canvasAgentPrincipal(w, r)
	if !ok {
		return
	}
	var body struct {
		Title string `json:"title"`
	}
	if !decodeCanvasAgent(w, r, &body) {
		return
	}
	x, e := service.RenameCanvasAgentSession(p, id, body.Title)
	if e != nil {
		failCanvasAgent(w, e)
		return
	}
	OK(w, x)
}
func CanvasAgentDeleteSession(w http.ResponseWriter, r *http.Request, id string) {
	p, ok := canvasAgentPrincipal(w, r)
	if !ok {
		return
	}
	if e := service.DeleteCanvasAgentSessionForPrincipal(p, id); e != nil {
		failCanvasAgent(w, e)
		return
	}
	OK(w, true)
}
func CanvasAgentStartRun(w http.ResponseWriter, r *http.Request, id string) {
	p, ok := canvasAgentPrincipal(w, r)
	if !ok {
		return
	}
	var body service.AgentRunRequest
	if !decodeCanvasAgent(w, r, &body) {
		return
	}
	x, e := service.StartCanvasAgentRun(r.Context(), p, id, body)
	if e != nil {
		failCanvasAgent(w, e)
		return
	}
	OK(w, x)
}
func CanvasAgentGetRun(w http.ResponseWriter, r *http.Request, id string) {
	p, ok := canvasAgentPrincipal(w, r)
	if !ok {
		return
	}
	x, _, e := service.GetCanvasAgentRunSnapshot(p, id)
	if e != nil {
		failCanvasAgent(w, e)
		return
	}
	OK(w, x)
}
func CanvasAgentCancelRun(w http.ResponseWriter, r *http.Request, id string) {
	p, ok := canvasAgentPrincipal(w, r)
	if !ok {
		return
	}
	x, e := service.CancelCanvasAgentRun(r.Context(), p, id)
	if e != nil {
		failCanvasAgent(w, e)
		return
	}
	OK(w, x)
}
func CanvasAgentApproveRun(w http.ResponseWriter, r *http.Request, id string) {
	p, ok := canvasAgentPrincipal(w, r)
	if !ok {
		return
	}
	var body struct {
		Token    string `json:"token"`
		Approved *bool  `json:"approved"`
	}
	if !decodeCanvasAgent(w, r, &body) {
		return
	}
	if body.Approved == nil {
		FailWithStatus(w, http.StatusBadRequest, "缺少审批决定")
		return
	}
	x, e := service.ApproveCanvasAgentRun(r.Context(), p, id, body.Token, *body.Approved)
	if e != nil {
		failCanvasAgent(w, e)
		return
	}
	OK(w, x)
}
func CanvasAgentRunEvents(w http.ResponseWriter, r *http.Request, id string) {
	p, ok := canvasAgentPrincipal(w, r)
	if !ok {
		return
	}
	after := int64(0)
	value := strings.TrimSpace(r.URL.Query().Get("after"))
	if value == "" {
		value = strings.TrimSpace(r.Header.Get("Last-Event-ID"))
	}
	if value != "" {
		var e error
		after, e = strconv.ParseInt(value, 10, 64)
		if e != nil || after < 0 {
			FailWithStatus(w, http.StatusBadRequest, "事件游标无效")
			return
		}
	}
	snap, _, e := service.GetCanvasAgentRunSnapshot(p, id)
	if e != nil {
		failCanvasAgent(w, e)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		FailWithStatus(w, http.StatusServiceUnavailable, "流式事件不可用")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("X-Accel-Buffering", "no")
	send := func(event service.AgentEvent) bool {
		raw, e := json.Marshal(event)
		if e != nil {
			return false
		}
		if _, e = fmt.Fprintf(w, "id: %d\ndata: %s\n\n", event.ID, raw); e != nil {
			return false
		}
		flusher.Flush()
		return true
	}
	// A complete snapshot replaces missed deltas. Attach never repeats a business operation.
	raw, _ := json.Marshal(snap)
	kind := "snapshot"
	if agentHandlerTerminal(snap.Status) {
		kind = "done"
	}
	if !send(service.AgentEvent{ID: snap.EventID, Kind: kind, Data: raw}) {
		return
	}
	if agentHandlerTerminal(snap.Status) {
		return
	}
	if snap.EventID > after {
		after = snap.EventID
	}
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-heartbeat.C:
			if _, e := io.WriteString(w, ": heartbeat\n\n"); e != nil {
				return
			}
			flusher.Flush()
		case <-ticker.C:
			events, e := service.ReadCanvasAgentEvents(p, id, after)
			if e != nil {
				return
			}
			for _, event := range events {
				if !send(event) {
					return
				}
				after = event.ID
				if event.Kind == "done" {
					return
				}
			}
			current, _, e := service.GetCanvasAgentRunSnapshot(p, id)
			if e != nil {
				return
			}
			if agentHandlerTerminal(current.Status) {
				raw, _ := json.Marshal(current)
				_ = send(service.AgentEvent{ID: current.EventID, Kind: "done", Data: raw})
				return
			}
		}
	}
}
func agentHandlerTerminal(s string) bool {
	return s == "success" || s == "error" || s == "cancelled" || s == "interrupted"
}
