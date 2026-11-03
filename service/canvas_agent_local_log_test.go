package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	appconfig "github.com/CrowWizard/canvas/config"
	"github.com/CrowWizard/canvas/model"
	"github.com/hurtener/Harbor/sdk/artifacts"
	"github.com/hurtener/Harbor/sdk/audit"
	"github.com/hurtener/Harbor/sdk/config"
	_ "github.com/hurtener/Harbor/sdk/drivers/prod"
	"github.com/hurtener/Harbor/sdk/events"
	"github.com/hurtener/Harbor/sdk/identity"
	"github.com/hurtener/Harbor/sdk/llm"
)

const canvasAgentDiagnosticTestSecret = "local-guard-provider-secret"

func canvasAgentDiagnosticTestLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	aiCallLogTestMu.Lock()
	previousDir, previousWriter, previousLogSink := appconfig.Cfg.AILogDir, log.Writer(), aiCallLogWriter
	previousLogs := canvasAgentDiagnosticTestLogSink
	appconfig.Cfg.AILogDir = t.TempDir()
	var stdout bytes.Buffer
	canvasAgentDiagnosticTestLogSink = []model.AICallLog{}
	aiCallLogWriter = func(item model.AICallLog) error { canvasAgentDiagnosticTestLogSink = append(canvasAgentDiagnosticTestLogSink, item); return nil }
	log.SetOutput(&stdout)
	t.Cleanup(func() {
		appconfig.Cfg.AILogDir = previousDir
		log.SetOutput(previousWriter)
		aiCallLogWriter = previousLogSink
		canvasAgentDiagnosticTestLogSink = previousLogs
		aiCallLogTestMu.Unlock()
	})
	return &stdout
}

var canvasAgentDiagnosticTestLogSink []model.AICallLog

func canvasAgentDiagnosticTestExecution() (*AgentExecution, model.ModelChannel) {
	return &AgentExecution{
		RunID: "diagnostic-run", SessionID: "diagnostic-session",
		User:   model.AuthUser{ID: "diagnostic-user", DisplayName: "Diagnostic User"},
		Config: map[string]any{"textModel": "diagnostic-model", "apiKey": canvasAgentDiagnosticTestSecret},
	}, model.ModelChannel{ID: "diagnostic-channel", Name: "Diagnostic Channel", APIKey: canvasAgentDiagnosticTestSecret, BaseURL: "https://private-provider.example/v1"}
}

// This fixture uses Open's production Bifrost/corrections/safety chain and a
// counting HTTP provider, not a fake client that simply returns the request.
func canvasAgentDiagnosticTestSDK(t *testing.T, handler http.HandlerFunc) (llm.LLMClient, *config.Config, context.Context, *atomic.Int64) {
	t.Helper()
	var providerCalls atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		providerCalls.Add(1)
		if handler != nil {
			handler(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"diagnostic-response","object":"chat.completion","model":"diagnostic-model","choices":[{"index":0,"message":{"role":"assistant","content":"accepted"},"finish_reason":"stop"}],"usage":{"prompt_tokens":5,"completion_tokens":2,"total_tokens":7}}`)
	}))
	t.Cleanup(server.Close)
	cfg := config.Defaults()
	cfg.LLM.Driver, cfg.LLM.Provider, cfg.LLM.Model = "bifrost", "openai", "diagnostic-model"
	cfg.LLM.APIKey, cfg.LLM.BaseURL = canvasAgentDiagnosticTestSecret, server.URL
	cfg.LLM.Timeout = 5 * time.Second
	cfg.LLM.ContextWindowReserve = .05
	cfg.LLM.NetworkDefaults.MaxRetries = 0
	output := 128
	cfg.LLM.ModelProfiles = map[string]config.LLMModelProfileConfig{
		cfg.LLM.Model: {ContextWindowTokens: 1024, TokenEstimator: "chars_div_4", JSONSchemaMode: "native", DefaultMaxTokens: &output},
	}
	store, err := artifacts.Open(context.Background(), config.ArtifactsConfig{Driver: "inmem"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close(context.Background()) })
	redactor, err := audit.Open(context.Background(), cfg.Audit)
	if err != nil {
		t.Fatal(err)
	}
	bus, err := events.Open(context.Background(), cfg.Events, redactor)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = bus.Close(context.Background()) })
	snapshot := llm.SnapshotFromConfig(cfg.LLM, cfg.Artifacts)
	// Governance is orthogonal to the real mandatory SDK safety rejection.
	snapshot.DisableGovernance = true
	client, err := llm.Open(context.Background(), snapshot, llm.Deps{Artifacts: store, Bus: bus})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close(context.Background()) })
	ctx, err := identity.WithRun(context.Background(), identity.Identity{TenantID: "diagnostic-tenant", UserID: "diagnostic-user", SessionID: "diagnostic-session"}, "diagnostic-run")
	if err != nil {
		t.Fatal(err)
	}
	return client, cfg, ctx, &providerCalls
}

func canvasAgentDiagnosticTestMetadata(t *testing.T, item model.AICallLog) canvasAgentFailureDiagnostic {
	t.Helper()
	body := item.ResponseBody
	if _, original, found := strings.Cut(body, "\n\n原始返回:\n"); found {
		body = original
	}
	var metadata canvasAgentFailureDiagnostic
	if err := json.Unmarshal([]byte(body), &metadata); err != nil {
		t.Fatalf("invalid diagnostic metadata: %v: %s", err, body)
	}
	return metadata
}

func TestCanvasAgentDiagnosticSDKRejectsBeforeProvider(t *testing.T) {
	stdout := canvasAgentDiagnosticTestLogs(t)
	inner, cfg, ctx, calls := canvasAgentDiagnosticTestSDK(t, nil)
	exec, ch := canvasAgentDiagnosticTestExecution()
	client := newCanvasAgentDiagnosticClient(inner, exec, ch, cfg)
	text := strings.Repeat("ordinary prompt ", 400)
	output := 192
	req := llm.CompleteRequest{Model: cfg.LLM.Model, MaxTokens: &output, Messages: []llm.ChatMessage{{Role: llm.RoleUser, Content: llm.Content{Text: &text}}}}
	_, err := client.Complete(ctx, req)
	if !errors.Is(err, llm.ErrContextWindowExceeded) || calls.Load() != 0 {
		t.Fatalf("expected local SDK rejection without provider work: calls=%d err=%v", calls.Load(), err)
	}
	item := canvasAgentProxyLogs(t, 1)[0]
	d := canvasAgentDiagnosticTestMetadata(t, item)
	snapshot := llm.SnapshotFromConfig(cfg.LLM, cfg.Artifacts)
	want := llm.EstimateRequestTokenSections(req, snapshot.ModelProfiles[cfg.LLM.Model])
	if item.Status != http.StatusBadRequest || d.ErrorCode != "ErrContextWindowExceeded" || d.Stage != "llm.complete.local_guard" || d.EstimateScope != "sdk_request_before_preparation" || d.UpstreamRequestSent == nil || *d.UpstreamRequestSent || d.UpstreamStatus != nil || !d.LocalRejection {
		t.Fatalf("wrong local-vs-upstream classification: %+v", d)
	}
	if d.EstimatedInputTokens == nil || *d.EstimatedInputTokens != want.Total() || d.Sections == nil || *d.Sections != want || d.ContextWindowTokens == nil || *d.ContextWindowTokens != 1024 || d.ReserveTokens == nil || *d.ReserveTokens != 52 || d.OutputReserve == nil || *d.OutputReserve != output || d.InputLimitExclusive == nil || *d.InputLimitExclusive != 780 || d.CapacityExceeded == nil || !*d.CapacityExceeded {
		t.Fatalf("SDK decision parameters were not persisted: %+v", d)
	}
	assertCanvasAgentLogContains(t, item.RequestBody, "canonical_request", "upstreamRequestSent=false", "ordinary prompt")
	assertCanvasAgentLogContains(t, stdout.String(), `"runId":"diagnostic-run"`, `"sessionId":"diagnostic-session"`, `"userId":"diagnostic-user"`, `"channelId":"diagnostic-channel"`, `"estimatedInputTokens":`, `"inputLimitExclusive":780`, `"comparison":`)
	if strings.Contains(stdout.String(), "ordinary prompt") {
		t.Fatal("stdout exposed canonical request body")
	}
	logCanvasAgentRuntimeFailure(exec, ch, cfg, fmt.Errorf("assemble: RunOnce: steering: %w", err))
	canvasAgentProxyLogs(t, 1)
}

func TestCanvasAgentDiagnosticUnknownModelDoesNotInventBudget(t *testing.T) {
	canvasAgentDiagnosticTestLogs(t)
	inner, cfg, ctx, calls := canvasAgentDiagnosticTestSDK(t, nil)
	exec, ch := canvasAgentDiagnosticTestExecution()
	client := newCanvasAgentDiagnosticClient(inner, exec, ch, cfg)
	text := "small request"
	_, err := client.Complete(ctx, llm.CompleteRequest{Model: "unknown-model", Messages: []llm.ChatMessage{{Role: llm.RoleUser, Content: llm.Content{Text: &text}}}})
	if !errors.Is(err, llm.ErrUnsupportedModel) || calls.Load() != 0 {
		t.Fatalf("missing SDK unsupported-model rejection: %v calls=%d", err, calls.Load())
	}
	d := canvasAgentDiagnosticTestMetadata(t, canvasAgentProxyLogs(t, 1)[0])
	if d.Model != "unknown-model" || d.ProfileKnown || d.ContextWindowTokens != nil || d.InputLimitExclusive != nil || d.EstimatedInputTokensKnown || d.EstimatedInputTokens != nil || d.Sections != nil || d.OutputLimitKnown || d.OutputReserve != nil {
		t.Fatalf("unknown model acquired a fabricated budget: %+v", d)
	}
}

type canvasAgentDiagnosticTestClient struct {
	complete func(context.Context, llm.CompleteRequest) (llm.CompleteResponse, error)
	close    func(context.Context) error
}

func (c *canvasAgentDiagnosticTestClient) Complete(ctx context.Context, req llm.CompleteRequest) (llm.CompleteResponse, error) {
	return c.complete(ctx, req)
}

func (c *canvasAgentDiagnosticTestClient) Close(ctx context.Context) error {
	if c.close != nil {
		return c.close(ctx)
	}
	return nil
}

func TestCanvasAgentDiagnosticRebuildCandidateUsesActualRejectedCandidate(t *testing.T) {
	canvasAgentDiagnosticTestLogs(t)
	sdk, cfg, ctx, providerCalls := canvasAgentDiagnosticTestSDK(t, nil)
	exec, ch := canvasAgentDiagnosticTestExecution()
	initial, candidate := "initial short text", strings.Repeat("rebuilt candidate ", 400)
	candidateMessages := []llm.ChatMessage{{Role: llm.RoleUser, Content: llm.Content{Text: &candidate}}}
	rebuilds := 0
	var sdkError error
	// The public SDK does not expose the runtime preparation context setter.
	// Invoke the same renderer seam, then submit its candidate to the real SDK
	// safety chain so the rejection and its numbers are not a mock echo.
	prepare := &canvasAgentDiagnosticTestClient{complete: func(ctx context.Context, req llm.CompleteRequest) (llm.CompleteResponse, error) {
		messages, err := req.RebuildMessages()
		if err != nil {
			return llm.CompleteResponse{}, err
		}
		req.Messages, req.RebuildMessages = messages, nil
		response, err := sdk.Complete(ctx, req)
		sdkError = err
		return response, err
	}}
	client := newCanvasAgentDiagnosticClient(prepare, exec, ch, cfg)
	req := llm.CompleteRequest{Model: cfg.LLM.Model, Messages: []llm.ChatMessage{{Role: llm.RoleUser, Content: llm.Content{Text: &initial}}}, RebuildMessages: func() ([]llm.ChatMessage, error) {
		rebuilds++
		return candidateMessages, nil
	}}
	_, err := client.Complete(ctx, req)
	if !errors.Is(err, llm.ErrContextWindowExceeded) || errors.Unwrap(err) != sdkError || rebuilds != 1 || providerCalls.Load() != 0 {
		t.Fatalf("candidate rejection or callback identity changed: err=%v rebuilds=%d calls=%d", err, rebuilds, providerCalls.Load())
	}
	item := canvasAgentProxyLogs(t, 1)[0]
	d := canvasAgentDiagnosticTestMetadata(t, item)
	candidateReq := req
	candidateReq.Messages = candidateMessages
	snapshot := llm.SnapshotFromConfig(cfg.LLM, cfg.Artifacts)
	want := llm.EstimateRequestTokenSections(candidateReq, snapshot.ModelProfiles[cfg.LLM.Model]).Total()
	if d.EstimateScope != "rebuild_candidate" || d.EstimatedInputTokens == nil || *d.EstimatedInputTokens != want || strings.Contains(item.RequestBody, initial) || !strings.Contains(item.RequestBody, candidate[:32]) {
		t.Fatalf("diagnostic claimed initial/final values instead of observed candidate: %+v", d)
	}
}

func TestCanvasAgentDiagnosticSuccessfulSDKCallAddsNoLocalLog(t *testing.T) {
	stdout := canvasAgentDiagnosticTestLogs(t)
	inner, cfg, ctx, calls := canvasAgentDiagnosticTestSDK(t, nil)
	exec, ch := canvasAgentDiagnosticTestExecution()
	client := newCanvasAgentDiagnosticClient(inner, exec, ch, cfg)
	text := "small accepted request"
	response, err := client.Complete(ctx, llm.CompleteRequest{Model: cfg.LLM.Model, Messages: []llm.ChatMessage{{Role: llm.RoleUser, Content: llm.Content{Text: &text}}}})
	if err != nil || response.Content != "accepted" || calls.Load() != 1 {
		t.Fatalf("production success changed: response=%+v err=%v calls=%d", response, err, calls.Load())
	}
	canvasAgentProxyLogs(t, 0)
	if strings.Contains(stdout.String(), "canvas_agent_failure") {
		t.Fatal("success was mislabeled a local rejection")
	}
}

func TestCanvasAgentDiagnosticFailedRebuildDoesNotClaimCandidate(t *testing.T) {
	canvasAgentDiagnosticTestLogs(t)
	exec, ch := canvasAgentDiagnosticTestExecution()
	cfg := config.Defaults()
	cfg.LLM.Model = "diagnostic-model"
	cfg.LLM.ModelProfiles = map[string]config.LLMModelProfileConfig{cfg.LLM.Model: {ContextWindowTokens: 1024}}
	text := "unchanged initial request"
	calls := 0
	rebuildErr := fmt.Errorf("renderer: %w", llm.ErrContextLeak)
	inner := &canvasAgentDiagnosticTestClient{complete: func(_ context.Context, req llm.CompleteRequest) (llm.CompleteResponse, error) {
		_, err := req.RebuildMessages()
		return llm.CompleteResponse{Content: "unchanged response"}, err
	}}
	client := newCanvasAgentDiagnosticClient(inner, exec, ch, cfg)
	response, err := client.Complete(context.Background(), llm.CompleteRequest{Messages: []llm.ChatMessage{{Role: llm.RoleUser, Content: llm.Content{Text: &text}}}, RebuildMessages: func() ([]llm.ChatMessage, error) {
		calls++
		return []llm.ChatMessage{{Role: llm.RoleUser}}, rebuildErr
	}})
	if !errors.Is(err, llm.ErrContextLeak) || errors.Unwrap(err) != rebuildErr || response.Content != "unchanged response" || calls != 1 {
		t.Fatalf("renderer error/output changed: response=%+v err=%v calls=%d", response, err, calls)
	}
	d := canvasAgentDiagnosticTestMetadata(t, canvasAgentProxyLogs(t, 1)[0])
	if d.EstimateScope != "sdk_request_before_preparation" || d.OutputLimitKnown || d.OutputReserve != nil || d.OutputReservationForComparison == nil || *d.OutputReservationForComparison != 0 {
		t.Fatalf("failed callback invented a candidate or output bound: %+v", d)
	}
}

func TestCanvasAgentDiagnosticSecretsAndLargeCanonicalBodyAreSafe(t *testing.T) {
	stdout := canvasAgentDiagnosticTestLogs(t)
	exec, ch := canvasAgentDiagnosticTestExecution()
	cfg := config.Defaults()
	cfg.LLM.Model = "diagnostic-model"
	cfg.LLM.APIKey, cfg.LLM.BaseURL = "sdk-proxy-secret", "http://local-private-proxy.example/run"
	cfg.LLM.ModelProfiles = map[string]config.LLMModelProfileConfig{cfg.LLM.Model: {ContextWindowTokens: 1024}}
	text := "head canonical prompt " + canvasAgentDiagnosticTestSecret + " " + cfg.LLM.APIKey + " https://raw-private.example/v1 " + strings.Repeat("ordinary unicode prompt 正常文字。 ", 10000) + " tail canonical prompt"
	original := fmt.Errorf("SDK %s %s %s {\"apiKey\":\"error-only-secret\"}: %w", canvasAgentDiagnosticTestSecret, cfg.LLM.APIKey, ch.BaseURL, llm.ErrContextWindowExceeded)
	inner := &canvasAgentDiagnosticTestClient{complete: func(context.Context, llm.CompleteRequest) (llm.CompleteResponse, error) {
		return llm.CompleteResponse{}, original
	}}
	client := newCanvasAgentDiagnosticClient(inner, exec, ch, cfg)
	_, err := client.Complete(context.Background(), llm.CompleteRequest{Model: cfg.LLM.Model, Messages: []llm.ChatMessage{{Role: llm.RoleUser, Content: llm.Content{Text: &text}}}, Extra: map[string]any{"apiKey": "extra-only-secret", "baseURL": "https://extra-private.example/v1", "ordinary": "extra-only-secret"}})
	if !errors.Is(err, original) || errors.Unwrap(err) != original {
		t.Fatal("sanitization changed original caller-visible error")
	}
	item := canvasAgentProxyLogs(t, 1)[0]
	all := item.RequestBody + item.ResponseBody + item.Error + stdout.String()
	canvasInferenceRequireSecretsAbsent(t, all, canvasAgentDiagnosticTestSecret, cfg.LLM.APIKey, cfg.LLM.BaseURL, ch.BaseURL, "raw-private.example", "extra-private.example", "extra-only-secret", "error-only-secret")
	if len(item.RequestBody) > canvasInferenceLogLimit || len(item.ResponseBody) > canvasInferenceLogLimit+len("canvas_agent_failure: ") || !utf8.ValidString(item.RequestBody) {
		t.Fatal("local diagnostic exceeded existing bounded UTF-8 capture")
	}
	assertCanvasAgentLogContains(t, item.RequestBody, "head canonical prompt", "tail canonical prompt", "[truncated; middle omitted]")
	if strings.Contains(stdout.String(), "canonical prompt") {
		t.Fatal("stdout printed the canonical body")
	}
}

func TestCanvasAgentDiagnosticRuntimeWithoutRequestKeepsUnknownEstimates(t *testing.T) {
	canvasAgentDiagnosticTestLogs(t)
	exec, ch := canvasAgentDiagnosticTestExecution()
	cfg := config.Defaults()
	cfg.LLM.Model = "diagnostic-model"
	cfg.LLM.ModelProfiles = map[string]config.LLMModelProfileConfig{cfg.LLM.Model: {ContextWindowTokens: 32768}}
	original := errors.New("retained context unavailable")
	logCanvasAgentRuntimeFailure(exec, ch, cfg, fmt.Errorf("assemble: RunOnce: %w", original))
	item := canvasAgentProxyLogs(t, 1)[0]
	d := canvasAgentDiagnosticTestMetadata(t, item)
	if item.RequestBody != "" || d.Stage != "runtime" || d.ErrorCode != "RuntimeFailure" || d.LocalRejection || d.UpstreamRequestSentKnown || d.UpstreamRequestSent != nil || d.EstimatedInputTokensKnown || d.EstimatedInputTokens != nil || d.Sections != nil || d.InputLimitExclusive != nil || d.ContextWindowTokens == nil || *d.ContextWindowTokens != 32768 || len(d.ErrorChain) != 2 || d.ErrorChain[1] != original.Error() {
		t.Fatalf("runtime failure fabricated request measurements: %+v", d)
	}
	logCanvasAgentRuntimeFailure(nil, model.ModelChannel{}, nil, errors.New("configuration failed before assembly"))
	d = canvasAgentDiagnosticTestMetadata(t, canvasAgentProxyLogs(t, 2)[1])
	if d.ConfigKnown || d.ProfileKnown || d.ContextWindowTokens != nil || d.EstimatedInputTokens != nil {
		t.Fatalf("nil config fabricated capacity: %+v", d)
	}
}

func TestCanvasAgentDiagnosticGuardClassification(t *testing.T) {
	canvasAgentDiagnosticTestLogs(t)
	exec, ch := canvasAgentDiagnosticTestExecution()
	for _, test := range []struct {
		err  error
		code string
	}{
		{llm.ErrContextWindowExceeded, "ErrContextWindowExceeded"},
		{llm.ErrContextLeak, "ErrContextLeak"},
		{llm.ErrUnsupportedModel, "ErrUnsupportedModel"},
		{llm.ErrInvalidConfig, "ErrInvalidConfig"},
		// SDK v1.32.1 has no public symbol for this exact leaf sentinel.
		{errors.New("llm: compaction did not reduce input"), "ErrCompactionNoProgress"},
	} {
		original := fmt.Errorf("outer SDK operation: %w", test.err)
		inner := &canvasAgentDiagnosticTestClient{complete: func(context.Context, llm.CompleteRequest) (llm.CompleteResponse, error) {
			return llm.CompleteResponse{}, original
		}}
		client := newCanvasAgentDiagnosticClient(inner, exec, ch, nil)
		_, err := client.Complete(context.Background(), llm.CompleteRequest{})
		if !errors.Is(err, test.err) || errors.Unwrap(err) != original {
			t.Fatalf("%s error chain changed: %v", test.code, err)
		}
		d := canvasAgentDiagnosticTestMetadata(t, canvasAgentDiagnosticTestLogSink[len(canvasAgentDiagnosticTestLogSink)-1])
		if d.ErrorCode != test.code || d.LocalStatus != http.StatusBadRequest {
			t.Fatalf("guard not classified: want=%s got=%+v", test.code, d)
		}
	}
}

func TestCanvasAgentDiagnosticSDKUpstream502IsNotLocalRejection(t *testing.T) {
	stdout := canvasAgentDiagnosticTestLogs(t)
	sdk, cfg, ctx, providerCalls := canvasAgentDiagnosticTestSDK(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadGateway)
		_, _ = io.WriteString(w, `{"error":{"message":"provider unavailable: llm: estimated tokens within reserve of model context window","type":"server_error"}}`)
	})
	exec, ch := canvasAgentDiagnosticTestExecution()
	var sdkError error
	inner := &canvasAgentDiagnosticTestClient{complete: func(ctx context.Context, req llm.CompleteRequest) (llm.CompleteResponse, error) {
		response, err := sdk.Complete(ctx, req)
		sdkError = err
		return response, err
	}}
	client := newCanvasAgentDiagnosticClient(inner, exec, ch, cfg)
	text := "small upstream request"
	_, err := client.Complete(ctx, llm.CompleteRequest{Model: cfg.LLM.Model, Messages: []llm.ChatMessage{{Role: llm.RoleUser, Content: llm.Content{Text: &text}}}})
	if err == nil || err != sdkError || providerCalls.Load() == 0 {
		t.Fatalf("upstream error identity/work changed: err=%v sdk=%v calls=%d", err, sdkError, providerCalls.Load())
	}
	canvasAgentProxyLogs(t, 0)
	if strings.Contains(stdout.String(), "canvas_agent_failure") {
		t.Fatal("provider 502 text was mistaken for a local guard sentinel")
	}
}
