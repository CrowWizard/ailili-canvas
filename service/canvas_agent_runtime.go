package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"

	appconfig "github.com/CrowWizard/canvas/config"
	"github.com/CrowWizard/canvas/model"
	"github.com/hurtener/Harbor/sdk/artifacts"
	"github.com/hurtener/Harbor/sdk/assemble"
	"github.com/hurtener/Harbor/sdk/config"
	_ "github.com/hurtener/Harbor/sdk/drivers/prod"
	"github.com/hurtener/Harbor/sdk/events"
	"github.com/hurtener/Harbor/sdk/planner"
	"github.com/hurtener/Harbor/sdk/telemetry"
	"github.com/hurtener/Harbor/sdk/tools"
	"github.com/hurtener/Harbor/sdk/tools/inproc"
)

const canvasAgentBatchTool = "canvas_actions"
const canvasAgentApprovalTool = "canvas_delete_approval"

type canvasActionsInput struct {
	Actions []AgentAction `json:"actions"`
}
type canvasActionsOutput struct {
	Results []AgentToolResult `json:"results"`
}

// Harbor v1.32.1 exposes concrete gates on Stack but omits an approval facade.
// Type inference preserves the actual public method signatures without importing internal packages.
func requestHarborApproval[T any](ctx context.Context, call func(context.Context, *T) (json.RawMessage, error), tool tools.Tool, id any, args json.RawMessage) error {
	var request T
	raw, e := json.Marshal(map[string]any{"Tool": tool, "Identity": id, "Args": args, "Tags": []string{"canvas-delete"}})
	if e != nil {
		return e
	}
	if e = json.Unmarshal(raw, &request); e != nil {
		return e
	}
	_, e = call(ctx, &request)
	return e
}
func resolveHarborApproval[T ~string, D ~string](ctx context.Context, call func(context.Context, T, D, string) error, token string, approved bool) error {
	decision := "reject"
	if approved {
		decision = "approve"
	}
	return call(ctx, T(token), D(decision), "canvas user decision")
}

func canvasHarborConfig(exec *AgentExecution, ch model.ModelChannel, proxyURL, proxyKey, skillPrompt string) (*config.Config, error) {
	cfg := config.Defaults()
	name := agentString(exec.Config["textModel"])
	if name == "" {
		name = agentString(exec.Config["model"])
	}
	cfg.State.Driver = "postgres"
	cfg.State.DSN = appconfig.Cfg.DatabaseDSN
	cfg.Artifacts.Driver = "postgres"
	cfg.Artifacts.DSN = appconfig.Cfg.DatabaseDSN
	cfg.Memory.Driver = "postgres"
	cfg.Memory.DSN = appconfig.Cfg.DatabaseDSN
	cfg.Memory.Strategy = "rolling_summary"
	cfg.Memory.RecentTurns = 20
	cfg.Tasks.Driver = "durable"
	cfg.Sessions.Turns.Driver = "postgres"
	cfg.Sessions.Turns.DSN = appconfig.Cfg.DatabaseDSN
	cfg.Sessions.IdleTTL = 24 * time.Hour
	cfg.Events.Driver = "inmem"
	cfg.LLM.Driver = "bifrost"
	cfg.LLM.Provider = "openai"
	if IsGeminiChannel(ch) {
		cfg.LLM.Provider = "gemini"
	}
	cfg.LLM.Model = name
	cfg.LLM.APIKey = proxyKey
	cfg.LLM.BaseURL = proxyURL
	cfg.LLM.Timeout = 10 * time.Minute
	// Read the selected model on every run; browser configuration cannot supply the window.
	limit, err := resolveAgentTextContextWindow(name, ch.ID == "byok")
	if err != nil {
		return nil, err
	}
	cfg.LLM.ModelProfiles = map[string]config.LLMModelProfileConfig{name: {ContextWindowTokens: limit, TokenEstimator: "chars_div_4", JSONSchemaMode: "native"}}
	profile := cfg.LLM.ModelProfiles[name]
	if enabled, ok := exec.Config["reasoningEnabled"].(bool); ok && !enabled {
		// Omit unsupported disable controls; provider defaults remain authoritative.
		profile.ReasoningEffort = ""
	} else if effort := agentString(exec.Config["reasoningEffort"]); effort != "" {
		switch effort {
		case "off", "low", "medium", "high":
			profile.ReasoningEffort = effort
		default:
			return nil, errors.New("当前模型不支持该推理强度设置")
		}
	}
	switch profile.ReasoningEffort {
	case "", "off", "low", "medium", "high":
	default:
		return nil, errors.New("模型的推理强度配置无效")
	}
	cfg.LLM.ModelProfiles[name] = profile
	cfg.LLM.NetworkDefaults.MaxRetries = 0
	cfg.Planner.Driver = "react"
	cfg.Planner.MaxSteps = 12
	parallel := false
	cfg.Planner.ParallelToolCalls = &parallel
	cfg.Planner.ExtraGuidance = skillPrompt + "\n所有画布操作必须通过 canvas_actions 一次传递 actions 数组；单批最多 12 个动作。get_generation_task/get_media_task_status 查询真实任务，set_agent_state 更新创作状态。不要声称未执行的操作已完成。动作参数 schema：" + agentJSON(CanvasAgentToolDefinitions())
	cfg.Planner.ExtraGuidance += "\n复杂创作先通过 update_plan 提交简短任务清单，执行期间更新并解释调整；简单问答不必建计划。计划项 ID 必须稳定。生成媒体动作使用 planItemId 关联任务，提交不代表生成成功；最终答复区分已完成和仍在生成的内容。"
	cfg.Planner.ExtraGuidance += "\n历史摘要中的 artifactId 指向完整执行证据，必要时通过 read_result 分页读取；只读当前会话的引用，不把短预览当作完整结果。"
	cfg.Tools.Entries = []config.ToolEntryConfig{{Name: canvasAgentApprovalTool, LoadingMode: "deferred", Approval: &config.ToolApprovalConfig{Policy: "deny-all", Reason: "删除画布节点需要用户确认"}}}
	cfg.Tools.BuiltIn = nil
	if e := cfg.ValidateCore(); e != nil {
		return nil, e
	}
	return cfg, nil
}

func executeCanvasAgentRun(ctx context.Context, r *canvasAgentRun, exec *AgentExecution, req AgentRunRequest, ch model.ModelChannel, skillPrompt string) {
	defer close(r.done)
	defer func() {
		r.cancel()
		canvasAgentRuntime.Lock()
		delete(canvasAgentRuntime.runs, r.run.ID)
		canvasAgentRuntime.Unlock()
	}()
	// Captured requests and configured provider credentials remain in memory only.
	proxy, e := openCanvasAgentProviderProxy(ctx, exec, ch)
	if e != nil {
		logCanvasAgentRuntimeFailure(exec, ch, nil, e)
		r.finish("error", canvasAgentPublicError(e, exec.Config, ch), "")
		return
	}
	defer proxy.Close()
	cfg, e := canvasHarborConfig(exec, ch, proxy.URL, proxy.Key, skillPrompt)
	if e != nil {
		logCanvasAgentRuntimeFailure(exec, ch, cfg, e)
		r.finish("error", canvasAgentPublicError(e, exec.Config, ch), "")
		return
	}
	protocolCorrections := 0
	stack, e := assemble.Assemble(ctx, cfg, assemble.Options{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), TelemetryOptions: []telemetry.Option{telemetry.WithWriter(io.Discard)}, RegisterCatalog: func(cat tools.ToolCatalog) error {
		policy := tools.DefaultPolicy()
		policy.MaxRetries = 0
		policy.TimeoutMS = 15 * 60 * 1000
		policy.RetryOn = []tools.ErrorClass{}
		if e := inproc.RegisterFunc(cat, canvasAgentBatchTool, func(callCtx context.Context, in canvasActionsInput) (canvasActionsOutput, error) {
			if e := callCtx.Err(); e != nil {
				return canvasActionsOutput{}, e
			}
			r.mu.Lock()
			stopped := r.run.CancelRequested
			r.mu.Unlock()
			if stopped {
				return canvasActionsOutput{}, context.Canceled
			}
			if _, e := normalizeCanvasAgentActions(in.Actions); e != nil {
				protocolCorrections++
				if protocolCorrections > 1 {
					return canvasActionsOutput{}, e
				}
				return canvasActionsOutput{Results: []AgentToolResult{{"ok": false, "code": "invalid_batch", "message": e.Error(), "entireBatchRejected": true, "correction": "没有执行任何本批动作。只允许一次纠正，按给定动作 schema 重新提交合法批次。"}}}, nil
			}
			results, e := ExecuteAgentActions(callCtx, exec, in.Actions)
			return canvasActionsOutput{Results: results}, e
		}, tools.WithDescription("Execute a prevalidated ordered batch of canvas actions. Use get_canvas_summary/get_node/skill reads/generation config/task reads/set_agent_state and structural/media actions. At most twelve actions; any invalid arguments reject the whole batch."), tools.WithSideEffect(tools.SideEffectStateful), tools.WithPolicy(policy)); e != nil {
			return e
		}
		return inproc.RegisterFunc(cat, canvasAgentApprovalTool, func(context.Context, canvasActionsInput) (canvasActionsOutput, error) {
			return canvasActionsOutput{}, errors.New("private approval descriptor cannot execute business actions")
		}, tools.WithLoading(tools.LoadingDeferred), tools.WithAuthScopes("canvas-private-approval"), tools.WithPolicy(policy))
	}})
	if e != nil {
		if stack != nil {
			_ = stack.Close(context.Background())
		}
		logCanvasAgentRuntimeFailure(exec, ch, cfg, e)
		r.finish("error", canvasAgentPublicError(e, exec.Config, ch), "")
		return
	}
	defer func() {
		r.mu.Lock()
		r.stack = nil
		r.mu.Unlock()
		closeCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = stack.Close(closeCtx)
	}()
	stack.LLM = newCanvasAgentDiagnosticClient(stack.LLM, exec, ch, cfg)
	// Persist the exact planner decision before Harbor dispatches it. The wrapper preserves
	// the request-context marker used by the resolved planner when present.
	stack.Planner, e = planner.Resolve(ctx, planner.ConfigFromOperator(cfg.Planner), planner.FactoryDeps{LLM: stack.LLM})
	if e != nil {
		logCanvasAgentRuntimeFailure(exec, ch, cfg, fmt.Errorf("planner: %w", e))
		r.finish("error", canvasAgentPublicError(e, exec.Config, ch), "")
		return
	}
	checkpointPlanner := canvasAgentCheckpointPlanner{inner: stack.Planner, checkpoint: exec.Checkpoint, persist: exec.PersistCheckpoint}
	if _, ok := stack.Planner.(planner.RequestContextPlanner); ok {
		stack.Planner = canvasAgentCheckpointRequestPlanner{canvasAgentCheckpointPlanner: checkpointPlanner}
	} else {
		stack.Planner = checkpointPlanner
	}
	stack.Executor = canvasAgentExecutor{delegate: stack.Executor}
	stack.Compression = newCanvasAgentCompression(stack, cfg)
	scope := artifacts.ArtifactScope{TenantID: r.identity.TenantID, UserID: r.identity.UserID, SessionID: r.identity.SessionID, TaskID: r.run.ID}
	exec.ReadResult = func(ctx context.Context, id string, offset int) (AgentToolResult, error) {
		return readCanvasAgentResult(ctx, stack.Artifacts, scope, id, offset)
	}
	r.mu.Lock()
	r.stack = stack
	_ = r.publishLocked("snapshot", nil)
	r.mu.Unlock()
	sub, e := stack.Bus.Subscribe(ctx, events.Filter{Tenant: r.identity.TenantID, User: r.identity.UserID, Session: r.identity.SessionID, Types: []events.EventType{"tool.approval_requested"}})
	if e != nil {
		logCanvasAgentRuntimeFailure(exec, ch, cfg, e)
		r.finish("error", canvasAgentPublicError(e, exec.Config, ch), "")
		return
	}
	defer sub.Cancel()
	observerDone := make(chan struct{})
	go func() {
		defer close(observerDone)
		for ev := range sub.Events() {
			// v1.32.1 native gate events carry only the identity triple. This stack belongs to one run.
			if ev.Identity.Identity != r.identity || (ev.Identity.RunID != "" && ev.Identity.RunID != r.run.ID) {
				continue
			}
			raw, e := json.Marshal(ev.Payload)
			if e != nil {
				logCanvasAgentRuntimeFailure(exec, ch, cfg, e)
				r.cancel()
				return
			}
			var payload struct {
				Tool       string
				PauseToken string
			}
			if e = json.Unmarshal(raw, &payload); e != nil {
				logCanvasAgentRuntimeFailure(exec, ch, cfg, e)
				r.cancel()
				return
			}
			if payload.Tool != canvasAgentApprovalTool {
				continue
			}
			if payload.PauseToken == "" {
				logCanvasAgentRuntimeFailure(exec, ch, cfg, errors.New("Harbor approval event missing pause token"))
				r.cancel()
				return
			}
			r.mu.Lock()
			if !r.run.CancelRequested {
				a := map[string]any{"token": payload.PauseToken, "title": "确认删除画布节点？", "nodeId": r.approvalNodeID}
				r.run.Status = "waiting"
				r.run.Activity = "等待删除确认"
				r.run.Approval = agentJSON(a)
				_ = r.publishLocked("approval", a)
			}
			r.mu.Unlock()
		}
	}()
	exec.Approve = func(callCtx context.Context, action AgentAction) error {
		if e := callCtx.Err(); e != nil {
			return e
		}
		gate := stack.Gates[canvasAgentApprovalTool]
		if gate == nil {
			return errors.New("Harbor 原生审批未配置")
		}
		desc, ok := stack.Catalog.Resolve(canvasAgentApprovalTool)
		if !ok {
			return errors.New("审批工具不可用")
		}
		r.mu.Lock()
		r.approvalNodeID = agentString(action.Arguments["nodeId"])
		r.mu.Unlock()
		e := requestHarborApproval(callCtx, gate.RunGuarded, desc.Tool, r.identity, json.RawMessage(agentJSON(action.Arguments)))
		if e != nil {
			return e
		}
		return callCtx.Err()
	}
	ids, contextText, e := prepareAgentReferences(ctx, stack, r.identity, r.run.ID, exec, req.References)
	if e != nil {
		sub.Cancel()
		<-observerDone
		logCanvasAgentRuntimeFailure(exec, ch, cfg, e)
		r.finish("error", canvasAgentPublicError(e, exec.Config, ch), "")
		return
	}
	goal := req.Prompt + "\n\n当前画布事实：" + contextText
	if req.recovery != nil {
		goal += "\n\n恢复检查点：\n" + canvasAgentCheckpointContext(req.recovery)
	}
	env, e := stack.RunOnce(ctx, goal, r.identity, assemble.WithRunID(r.run.ID), assemble.WithInputArtifacts(ids...), assemble.WithStream(func(ev assemble.StreamEvent) {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.run.CancelRequested {
			return
		}
		switch ev.Kind {
		case assemble.StreamToken:
			if ev.Reasoning {
				return
			}
			r.appendTextLocked(ev.Text)
		case assemble.StreamToolDispatched:
			r.run.Activity = "画布操作已提交"
			_ = r.publishLocked("status", map[string]any{"status": r.run.Status, "activity": r.run.Activity})
		case assemble.StreamStep:
			if !ev.Reasoning {
				r.closeTextLocked()
				if r.checkpoint != nil {
					if r.checkpoint.CurrentStep == 0 {
						r.checkpoint.CurrentStep = r.checkpoint.LastCompletedStep + 1
					}
					r.checkpoint.LastCompletedStep = r.checkpoint.CurrentStep
					r.checkpoint.Steps = append(r.checkpoint.Steps, canvasAgentCheckpointStep{Index: r.checkpoint.CurrentStep, Status: "completed", Context: r.checkpoint.Goal})
					r.checkpoint.CurrentStep++
				}
				_ = r.publishLocked("snapshot", nil)
			}
		}
	}))
	sub.Cancel()
	<-observerDone
	if e != nil {
		logCanvasAgentRuntimeFailure(exec, ch, cfg, e)
		status := "error"
		if ctx.Err() != nil {
			status = "cancelled"
		}
		if errors.Is(e, assemble.ErrRetainedContextUnsettled) {
			status = "interrupted"
		}
		r.finish(status, canvasAgentPublicError(e, exec.Config, ch), "")
		return
	}
	status := "success"
	message := ""
	if env.FinishReason != string(planner.FinishGoal) {
		status = "error"
		message = canvasAgentFinishMessage(env.FinishReason)
		logCanvasAgentRuntimeFailure(exec, ch, cfg, fmt.Errorf("Harbor execution finished without goal: finishReason=%s", env.FinishReason))
		if env.FinishReason == string(planner.FinishCancelled) {
			status = "cancelled"
		}
	}
	r.finish(status, message, env.Answer)
}

func safeAgentRuntimeError(e error, cfg map[string]any, ch model.ModelChannel) string {
	if e == nil {
		return ""
	}
	text := e.Error()
	for _, secret := range []string{ch.APIKey, ch.BaseURL, agentString(cfg["apiKey"]), agentString(cfg["baseUrl"])} {
		if secret != "" {
			text = strings.ReplaceAll(text, secret, "[redacted]")
		}
	}
	if len(text) > 4000 {
		text = text[:4000]
	}
	return text
}
