package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/hurtener/Harbor/sdk/assemble"
	"github.com/hurtener/Harbor/sdk/identity"
	"github.com/CrowWizard/ailili-canvas/model"
	"github.com/CrowWizard/ailili-canvas/repository"
)

const canvasAgentGuestTTL = 24 * time.Hour

type AgentRunSnapshot struct {
	ID        string                      `json:"id"`
	SessionID string                      `json:"sessionId"`
	Status    string                      `json:"status"`
	Text      string                      `json:"text"`
	Blocks    []model.CanvasAgentBlock    `json:"blocks"`
	Plan      []model.CanvasAgentPlanItem `json:"plan"`
	Activity  string                      `json:"activity,omitempty"`
	Error     string                      `json:"error,omitempty"`
	Project   map[string]any              `json:"project,omitempty"`
	State     map[string]any              `json:"state,omitempty"`
	Approval  map[string]any              `json:"approval,omitempty"`
	EventID   int64                       `json:"eventId"`
}
type CanvasAssistantSessionView struct {
	ID             string           `json:"id"`
	ProjectID      string           `json:"projectId"`
	Local          bool             `json:"local"`
	Title          string           `json:"title"`
	Messages       []map[string]any `json:"messages"`
	ActiveSkillIDs []string         `json:"activeSkillIds,omitempty"`
	AgentState     map[string]any   `json:"agentState"`
	ActiveRunID    string           `json:"activeRunId,omitempty"`
	LastRunID      string           `json:"lastRunId,omitempty"`
	CreatedAt      string           `json:"createdAt"`
	UpdatedAt      string           `json:"updatedAt"`
	ExpiresAt      string           `json:"expiresAt,omitempty"`
}
type CanvasAgentPrincipal struct {
	UserID         string
	GuestTokenHash string
}
type canvasAgentRun struct {
	mu             sync.Mutex
	run            model.CanvasAgentRun
	session        model.CanvasAssistantSession
	cancel         context.CancelFunc
	done           chan struct{}
	stack          *assemble.Stack
	identity       identity.Identity
	approvalNodeID string
	persistenceErr error
	blocks         []model.CanvasAgentBlock
	plan           []model.CanvasAgentPlanItem
	currentTextID  string
}

var canvasAgentRuntime = struct {
	sync.Mutex
	runs    map[string]*canvasAgentRun
	closing bool
}{runs: make(map[string]*canvasAgentRun)}

func agentNow() string       { return time.Now().UTC().Format(time.RFC3339Nano) }
func agentJSON(v any) string { b, _ := json.Marshal(v); return string(b) }
func agentObject(v string) map[string]any {
	out := map[string]any{}
	_ = json.Unmarshal([]byte(v), &out)
	if out == nil {
		return map[string]any{}
	}
	return out
}
func agentString(v any) string { s, _ := v.(string); return strings.TrimSpace(s) }
func agentNumber(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case json.Number:
		x, _ := n.Int64()
		return int(x)
	}
	return 0
}
func agentTerminal(s string) bool {
	return s == "success" || s == "error" || s == "cancelled" || s == "interrupted"
}
func agentInitialState() map[string]any {
	return map[string]any{"phase": "intake", "approvedNodeIds": []string{}, "referenceNodeIds": []string{}, "pendingTaskIds": []string{}, "completedTaskIds": []string{}}
}

func StartCanvasAgentRuntime(ctx context.Context) error {
	if err := repository.InterruptCanvasAgentRuns(agentNow()); err != nil {
		return err
	}
	return repository.CleanupCanvasAgentGuests(agentNow())
}
func CloseCanvasAgentRuntime(ctx context.Context) error {
	canvasAgentRuntime.Lock()
	canvasAgentRuntime.closing = true
	runs := make([]*canvasAgentRun, 0, len(canvasAgentRuntime.runs))
	for _, r := range canvasAgentRuntime.runs {
		runs = append(runs, r)
	}
	canvasAgentRuntime.Unlock()
	for _, r := range runs {
		r.cancel()
	}
	for _, r := range runs {
		select {
		case <-r.done:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}
func hashCanvasAgentToken(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}
func NewCanvasAgentGuest() (string, string, error) {
	b := make([]byte, 32)
	if _, e := rand.Read(b); e != nil {
		return "", "", e
	}
	token := hex.EncodeToString(b)
	expires := time.Now().UTC().Add(canvasAgentGuestTTL).Format(time.RFC3339Nano)
	e := repository.CreateCanvasAgentGuest(model.CanvasAgentGuest{TokenHash: hashCanvasAgentToken(token), CreatedAt: agentNow(), ExpiresAt: expires})
	return token, expires, e
}
func ResolveCanvasAgentGuest(token string) (CanvasAgentPrincipal, bool, error) {
	if len(strings.TrimSpace(token)) != 64 {
		return CanvasAgentPrincipal{}, false, nil
	}
	hash := hashCanvasAgentToken(token)
	_, ok, e := repository.GetCanvasAgentGuest(hash)
	return CanvasAgentPrincipal{GuestTokenHash: hash}, ok, e
}
func checkAgentPrincipal(p CanvasAgentPrincipal) error {
	if p.UserID != "" {
		return nil
	}
	if p.GuestTokenHash == "" {
		return errors.New("请先登录或获取临时工作区令牌")
	}
	_, ok, e := repository.GetCanvasAgentGuest(p.GuestTokenHash)
	if e != nil {
		return e
	}
	if !ok {
		return errors.New("临时工作区已过期")
	}
	return nil
}
func agentScope(p CanvasAgentPrincipal) string {
	if p.UserID != "" {
		return "user:" + p.UserID
	}
	return "guest:" + p.GuestTokenHash
}

func CanvasAgentSessionView(x model.CanvasAssistantSession) CanvasAssistantSessionView {
	var messages []map[string]any
	var skills []string
	_ = json.Unmarshal([]byte(x.Messages), &messages)
	_ = json.Unmarshal([]byte(x.ActiveSkillIDs), &skills)
	if messages == nil {
		messages = []map[string]any{}
	}
	return CanvasAssistantSessionView{ID: x.ID, ProjectID: x.ProjectID, Local: x.Local, Title: x.Title, Messages: messages, ActiveSkillIDs: skills, AgentState: agentObject(x.AgentState), ActiveRunID: x.ActiveRunID, LastRunID: x.LastRunID, CreatedAt: x.CreatedAt, UpdatedAt: x.UpdatedAt, ExpiresAt: x.ExpiresAt}
}
func ListCanvasAgentSessionViews(p CanvasAgentPrincipal, projectID string, local *bool) ([]CanvasAssistantSessionView, error) {
	if e := checkAgentPrincipal(p); e != nil {
		return nil, e
	}
	xs, e := repository.ListCanvasAgentSessions(p.UserID, p.GuestTokenHash, local, projectID)
	if e != nil {
		return nil, e
	}
	out := make([]CanvasAssistantSessionView, 0, len(xs))
	for _, x := range xs {
		if e := checkAgentSessionScope(p, x); e == nil {
			out = append(out, CanvasAgentSessionView(x))
		}
	}
	return out, nil
}
func checkAgentSessionScope(p CanvasAgentPrincipal, s model.CanvasAssistantSession) error {
	if e := checkAgentPrincipal(p); e != nil {
		return e
	}
	if s.ExpiresAt != "" && s.ExpiresAt <= agentNow() {
		return errors.New("临时工作区已过期")
	}
	if !s.Local {
		_, e := loadAgentSyncedProject(p.UserID, s.ProjectID)
		return e
	}
	return nil
}
func getAgentSession(p CanvasAgentPrincipal, id string) (model.CanvasAssistantSession, error) {
	s, ok, e := repository.GetCanvasAgentSession(id, p.UserID, p.GuestTokenHash)
	if e != nil {
		return s, e
	}
	if !ok {
		return s, errors.New("会话不存在")
	}
	return s, checkAgentSessionScope(p, s)
}
func GetCanvasAgentSessionView(p CanvasAgentPrincipal, id string) (CanvasAssistantSessionView, bool, error) {
	s, e := getAgentSession(p, id)
	return CanvasAgentSessionView(s), e == nil, e
}
func CreateCanvasAgentSession(p CanvasAgentPrincipal, projectID string, local bool, title string) (CanvasAssistantSessionView, error) {
	if e := checkAgentPrincipal(p); e != nil {
		return CanvasAssistantSessionView{}, e
	}
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return CanvasAssistantSessionView{}, errors.New("缺少画布项目")
	}
	if !local {
		if p.UserID == "" {
			return CanvasAssistantSessionView{}, errors.New("临时工作区仅支持本地画布")
		}
		if _, e := loadAgentSyncedProject(p.UserID, projectID); e != nil {
			return CanvasAssistantSessionView{}, e
		}
	}
	title = strings.TrimSpace(title)
	if title == "" {
		title = "新会话"
	}
	expires := ""
	if local {
		expires = time.Now().UTC().Add(canvasAgentGuestTTL).Format(time.RFC3339Nano)
		if p.GuestTokenHash != "" {
			g, _, e := repository.GetCanvasAgentGuest(p.GuestTokenHash)
			if e != nil {
				return CanvasAssistantSessionView{}, e
			}
			expires = g.ExpiresAt
		}
	}
	s, e := repository.CreateCanvasAgentSession(model.CanvasAssistantSession{UserID: p.UserID, GuestTokenHash: p.GuestTokenHash, ProjectID: projectID, Local: local, Title: title, Messages: "[]", ActiveSkillIDs: "[]", AgentState: agentJSON(agentInitialState()), CreatedAt: agentNow(), UpdatedAt: agentNow(), ExpiresAt: expires})
	return CanvasAgentSessionView(s), e
}
func RenameCanvasAgentSession(p CanvasAgentPrincipal, id, title string) (CanvasAssistantSessionView, error) {
	s, e := getAgentSession(p, id)
	if e != nil {
		return CanvasAssistantSessionView{}, e
	}
	title = strings.TrimSpace(title)
	if title == "" || len([]rune(title)) > 200 {
		return CanvasAssistantSessionView{}, errors.New("会话标题无效")
	}
	if e = repository.RenameCanvasAgentSession(s.ID, title, agentNow()); e != nil {
		return CanvasAssistantSessionView{}, e
	}
	s.Title = title
	s.UpdatedAt = agentNow()
	return CanvasAgentSessionView(s), nil
}
func DeleteCanvasAgentSessionForPrincipal(p CanvasAgentPrincipal, id string) error {
	s, e := getAgentSession(p, id)
	if e != nil {
		return e
	}
	if s.ActiveRunID != "" {
		if _, e := CancelCanvasAgentRun(context.Background(), p, s.ActiveRunID); e != nil {
			return e
		}
	}
	return repository.DeleteCanvasAgentSession(s.ID, p.UserID, p.GuestTokenHash)
}

func loadAgentSyncedProject(userID, projectID string) (map[string]any, error) {
	if userID == "" {
		return nil, errors.New("请先登录")
	}
	xs, e := repository.ListUserCanvasProjects(userID)
	if e != nil {
		return nil, e
	}
	for _, x := range xs {
		if x.ID == projectID {
			flow, e := repository.GetUserFlow(userID, projectID)
			if e != nil {
				return nil, e
			}
			raw, e := composeCanvasProject(x, flow)
			if e != nil {
				return nil, e
			}
			return agentObject(string(raw)), nil
		}
	}
	return nil, errors.New("画布不存在")
}
func snapshotFromRun(x model.CanvasAgentRun) AgentRunSnapshot {
	a := agentObject(x.Approval)
	if len(a) == 0 {
		a = nil
	}
	blocks, plan := agentRunProgress(x)
	return AgentRunSnapshot{ID: x.ID, SessionID: x.SessionID, Status: x.Status, Text: x.Text, Blocks: blocks, Plan: plan, Activity: x.Activity, Error: x.Error, Project: agentObject(x.Project), State: agentObject(x.State), Approval: a, EventID: x.EventID}
}
func getAgentRun(p CanvasAgentPrincipal, id string) (model.CanvasAgentRun, model.CanvasAssistantSession, error) {
	x, ok, e := repository.GetCanvasAgentRun(id, p.UserID, p.GuestTokenHash)
	if e != nil {
		return x, model.CanvasAssistantSession{}, e
	}
	if !ok {
		return x, model.CanvasAssistantSession{}, errors.New("运行不存在")
	}
	s, e := getAgentSession(p, x.SessionID)
	return x, s, e
}
func GetCanvasAgentRunSnapshot(p CanvasAgentPrincipal, id string) (AgentRunSnapshot, bool, error) {
	x, s, e := getAgentRun(p, id)
	if e != nil {
		return AgentRunSnapshot{}, false, e
	}
	var project map[string]any
	if s.Local {
		w, ok, e := repository.GetCanvasAgentWorkspace(agentScope(p), s.ProjectID)
		if e != nil {
			return AgentRunSnapshot{}, false, e
		}
		if ok {
			project = agentObject(w.Project)
		}
	} else {
		project, e = loadAgentSyncedProject(p.UserID, s.ProjectID)
		if e != nil {
			return AgentRunSnapshot{}, false, e
		}
	}
	snap := snapshotFromRun(x)
	if project != nil {
		snap.Project = project
		reconcileAgentProgress(snap.Blocks, snap.Plan, project)
	}
	return snap, true, nil
}

func StartCanvasAgentRun(ctx context.Context, p CanvasAgentPrincipal, sessionID string, req AgentRunRequest) (AgentRunSnapshot, error) {
	canvasAgentRuntime.Lock()
	defer canvasAgentRuntime.Unlock()
	if canvasAgentRuntime.closing {
		return AgentRunSnapshot{}, errors.New("Agent 服务正在退出")
	}
	for _, active := range canvasAgentRuntime.runs {
		if active.identity.SessionID == sessionID {
			return AgentRunSnapshot{}, errors.New("会话中的执行尚未退出，请稍后重试")
		}
	}
	sess, e := getAgentSession(p, sessionID)
	if e != nil {
		return AgentRunSnapshot{}, e
	}
	if strings.TrimSpace(req.Prompt) == "" || len(req.Prompt) > 100000 {
		return AgentRunSnapshot{}, errors.New("提示词不能为空或超过 100000 字节")
	}
	if req.Local != sess.Local {
		return AgentRunSnapshot{}, errors.New("工作区类型与会话不一致")
	}
	if sess.ActiveRunID != "" {
		if active, ok, e := repository.GetCanvasAgentRun(sess.ActiveRunID, p.UserID, p.GuestTokenHash); e != nil {
			return AgentRunSnapshot{}, e
		} else if ok && !agentTerminal(active.Status) {
			return AgentRunSnapshot{}, errors.New("会话已有运行中的任务")
		}
	}
	submitted := map[string]any{}
	if len(req.Project) > 0 && json.Unmarshal(req.Project, &submitted) != nil {
		return AgentRunSnapshot{}, errors.New("画布数据无效")
	}
	if submitted == nil || agentString(submitted["id"]) != sess.ProjectID {
		return AgentRunSnapshot{}, errors.New("画布项目与会话不一致")
	}
	var project map[string]any
	if sess.Local {
		project, e = admitAgentLocalProject(p, sess, submitted)
	} else {
		project, e = loadAgentSyncedProject(p.UserID, sess.ProjectID)
		if e == nil && agentNumber(submitted["flowRevision"]) != agentNumber(project["flowRevision"]) {
			e = FlowRevisionConflictError{CurrentRevision: agentNumber(project["flowRevision"])}
		}
	}
	if e != nil {
		return AgentRunSnapshot{}, e
	}
	cfg := map[string]any{}
	for k, v := range req.Config {
		cfg[k] = v
	}
	for k, v := range req.AgentConfig {
		cfg[k] = v
	}
	req.Config = cfg
	displayRefs := make([]map[string]any, 0, len(req.References))
	for _, ref := range req.References {
		safe := map[string]any{}
		for _, key := range []string{"id", "type", "title", "label", "storageKey", "mimeType", "text"} {
			if v, ok := ref[key].(string); ok {
				safe[key] = v
			}
		}
		displayRefs = append(displayRefs, safe)
	}
	user := model.AuthUser{Role: model.UserRoleGuest}
	if p.UserID != "" {
		u, ok, e := repository.GetUserByID(p.UserID)
		if e != nil {
			return AgentRunSnapshot{}, e
		}
		if !ok || u.Status != model.UserStatusActive {
			return AgentRunSnapshot{}, errors.New("账号不可用")
		}
		user = model.PublicUser(u)
	}
	exec := &AgentExecution{User: user, SessionID: sess.ID, Local: sess.Local, Project: project, State: agentObject(sess.AgentState), Config: cfg, SelectedNodeIDs: req.SelectedNodeIDs}
	skillPrompt, e := BuildAgentSkillPrompt(ctx, exec, req.SkillIDs)
	if e != nil {
		return AgentRunSnapshot{}, e
	}
	channel, e := resolveAgentTextChannel(exec)
	if e != nil {
		return AgentRunSnapshot{}, e
	}
	run := model.CanvasAgentRun{SessionID: sess.ID, UserID: p.UserID, GuestTokenHash: p.GuestTokenHash, ProjectID: sess.ProjectID, Status: "running", Prompt: req.Prompt, Project: agentJSON(project), State: agentJSON(exec.State), CreatedAt: agentNow(), UpdatedAt: agentNow()}
	run, sess, e = repository.ClaimCanvasAgentRun(run, req.SkillIDs, displayRefs)
	if e != nil {
		return AgentRunSnapshot{}, e
	}
	runCtx, cancel := context.WithCancel(context.Background())
	if p.GuestTokenHash != "" {
		expires, _ := time.Parse(time.RFC3339Nano, sess.ExpiresAt)
		var deadlineCancel context.CancelFunc
		runCtx, deadlineCancel = context.WithDeadline(runCtx, expires)
		baseCancel := cancel
		cancel = func() { baseCancel(); deadlineCancel() }
	}
	id := identity.Identity{TenantID: "infinite-canvas", UserID: agentScope(p), SessionID: sess.ID}
	cr := &canvasAgentRun{run: run, session: sess, cancel: cancel, done: make(chan struct{}), identity: id}
	canvasAgentRuntime.runs[run.ID] = cr
	exec.RunID = run.ID
	bindCanvasAgentPersistence(cr, exec, p)
	go executeCanvasAgentRun(runCtx, cr, exec, req, channel, skillPrompt)
	return snapshotFromRun(run), nil
}

func (r *canvasAgentRun) publishLocked(kind string, data any) error {
	if r.persistenceErr != nil {
		return r.persistenceErr
	}
	r.run.EventID++
	r.run.UpdatedAt = agentNow()
	r.reconcileProgressLocked()
	r.run.Blocks, r.run.Plan = agentJSON(r.blocks), agentJSON(r.plan)
	if kind == "snapshot" || kind == "done" {
		data = snapshotFromRun(r.run)
	}
	raw, e := json.Marshal(data)
	if e != nil {
		return e
	}
	r.session.AgentState = r.run.State
	r.session.UpdatedAt = r.run.UpdatedAt
	var messages []map[string]any
	_ = json.Unmarshal([]byte(r.session.Messages), &messages)
	for _, m := range messages {
		if agentString(m["id"]) == r.run.ID+"_assistant" {
			m["text"] = r.run.Text
			m["runId"] = r.run.ID
			m["eventId"] = r.run.EventID
			m["blocks"], m["plan"] = r.blocks, r.plan
			m["activity"] = r.run.Activity
			status := r.run.Status
			if status == "cancelled" || status == "interrupted" {
				status = "error"
			}
			m["status"] = status
		}
	}
	r.session.Messages = agentJSON(messages)
	if agentTerminal(r.run.Status) {
		r.session.ActiveRunID = ""
	}
	e = repository.CommitCanvasAgentProjection(r.run, r.session, model.CanvasAgentEvent{RunID: r.run.ID, ID: r.run.EventID, Kind: kind, Data: string(raw), CreatedAt: agentNow()})
	if e != nil {
		r.persistenceErr = e
		r.cancel()
	}
	return e
}
func (r *canvasAgentRun) finish(status, msg, text string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.run.CancelRequested {
		status = "cancelled"
		msg = "执行已停止"
	}
	r.run.Status = status
	r.run.Activity = ""
	r.run.Error = msg
	r.run.Approval = ""
	r.finishProgressLocked(status, msg, text)
	_ = r.publishLocked("done", nil)
}
func CancelCanvasAgentRun(ctx context.Context, p CanvasAgentPrincipal, id string) (AgentRunSnapshot, error) {
	x, _, e := getAgentRun(p, id)
	if e != nil {
		return AgentRunSnapshot{}, e
	}
	if agentTerminal(x.Status) {
		return snapshotFromRun(x), nil
	}
	canvasAgentRuntime.Lock()
	r := canvasAgentRuntime.runs[id]
	canvasAgentRuntime.Unlock()
	if r != nil {
		r.mu.Lock()
		r.run.CancelRequested = true
		r.cancel()
		r.run.Status = "cancelled"
		r.run.Approval = ""
		r.run.Activity = ""
		r.finishProgressLocked("cancelled", "执行已停止，已提交的媒体任务会继续处理", "")
		e = r.publishLocked("done", nil)
		snap := snapshotFromRun(r.run)
		r.mu.Unlock()
		return snap, e
	}
	x.Status = "cancelled"
	x.Approval = ""
	x.CancelRequested = true
	x.UpdatedAt = agentNow()
	e = repository.SaveCanvasAgentRun(x)
	return snapshotFromRun(x), e
}
func ApproveCanvasAgentRun(ctx context.Context, p CanvasAgentPrincipal, id, token string, approved bool) (AgentRunSnapshot, error) {
	_, _, e := getAgentRun(p, id)
	if e != nil {
		return AgentRunSnapshot{}, e
	}
	canvasAgentRuntime.Lock()
	r := canvasAgentRuntime.runs[id]
	canvasAgentRuntime.Unlock()
	if r == nil {
		return AgentRunSnapshot{}, errors.New("执行已中断；旧审批不能重放操作")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	a := agentObject(r.run.Approval)
	if r.run.Status != "waiting" || token == "" || agentString(a["token"]) != token || r.stack == nil {
		return AgentRunSnapshot{}, errors.New("审批已过期或已处理")
	}
	gate := r.stack.Gates[canvasAgentApprovalTool]
	if gate == nil {
		return AgentRunSnapshot{}, errors.New("Harbor 审批未配置")
	}
	resolveCtx, e := identity.With(ctx, r.identity)
	if e != nil {
		return AgentRunSnapshot{}, e
	}
	e = resolveHarborApproval(resolveCtx, gate.ResolveApproval, token, approved)
	if e != nil {
		return AgentRunSnapshot{}, e
	}
	r.run.Status = "running"
	r.run.Approval = ""
	r.run.Activity = "审批已处理"
	e = r.publishLocked("snapshot", nil)
	return snapshotFromRun(r.run), e
}

// SSE reads the persistent UI journal; observing has no execution or replay side effects.
func ReadCanvasAgentEvents(p CanvasAgentPrincipal, id string, after int64) ([]AgentEvent, error) {
	if _, _, e := getAgentRun(p, id); e != nil {
		return nil, e
	}
	xs, e := repository.ListCanvasAgentEvents(id, after)
	if e != nil {
		return nil, e
	}
	out := make([]AgentEvent, 0, len(xs))
	for _, x := range xs {
		out = append(out, AgentEvent{ID: x.ID, Kind: x.Kind, Data: json.RawMessage(x.Data)})
	}
	return out, nil
}
