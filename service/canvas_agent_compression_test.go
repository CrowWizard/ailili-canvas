package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/hurtener/Harbor/sdk/artifacts"
	"github.com/hurtener/Harbor/sdk/assemble"
	"github.com/hurtener/Harbor/sdk/config"
	"github.com/hurtener/Harbor/sdk/identity"
	"github.com/hurtener/Harbor/sdk/llm"
	"github.com/hurtener/Harbor/sdk/planner"
)

const canvasAgentCompressionTestSummary = `{"goals":["finish the edit"],"facts":["earlier reads completed; exact source is recoverable"],"pending":["verify the latest edit"],"last_output_digest":"historical evidence retained, not a new tool execution","note":"preserve outcomes and unresolved work"}`

type canvasAgentCompressionTestClient struct {
	calls    int
	complete func(context.Context, llm.CompleteRequest, int) (llm.CompleteResponse, error)
}

func (c *canvasAgentCompressionTestClient) Complete(ctx context.Context, req llm.CompleteRequest) (llm.CompleteResponse, error) {
	c.calls++
	return c.complete(ctx, req, c.calls)
}

func (*canvasAgentCompressionTestClient) Close(context.Context) error { return nil }

func canvasAgentCompressionTestConfig(window int) *config.Config {
	cfg := config.Defaults()
	cfg.LLM.Model = "compression-test"
	cfg.LLM.ContextWindowReserve = 0.05
	cfg.LLM.ModelProfiles = map[string]config.LLMModelProfileConfig{cfg.LLM.Model: {ContextWindowTokens: window, TokenEstimator: "chars_div_4", JSONSchemaMode: "native"}}
	return cfg
}

func canvasAgentCompressionTestContext() planner.RunContext {
	return planner.RunContext{
		Quadruple: identity.Quadruple{Identity: identity.Identity{TenantID: "tenant", UserID: "user", SessionID: "session"}, RunID: "run"},
		Query:     "finish the edit", Goal: "finish the edit", Budget: planner.Budget{TokenBudget: 10},
	}
}

func canvasAgentCompressionTestStore(t *testing.T) artifacts.ArtifactStore {
	t.Helper()
	store, err := artifacts.Open(context.Background(), config.ArtifactsConfig{Driver: "inmem"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close(context.Background()) })
	return store
}

func canvasAgentCompressionTestPayload(t *testing.T, req llm.CompleteRequest) canvasAgentCompressionPayload {
	t.Helper()
	if req.Model != "compression-test" || req.MaxTokens == nil || *req.MaxTokens <= 0 || req.RebuildMessages != nil || req.Validator != nil || len(req.Tools) != 0 || len(req.Messages) != 2 || req.Messages[0].Role != llm.RoleSystem || req.Messages[1].Role != llm.RoleUser || req.Messages[1].Content.Text == nil {
		t.Fatalf("maintenance request escaped bounded text-only contract: %+v", req)
	}
	if req.ResponseFormat == nil || req.ResponseFormat.Kind != llm.FormatJSONSchema || !json.Valid(req.ResponseFormat.JSONSchema) {
		t.Fatal("maintenance lost native JSON schema")
	}
	var payload canvasAgentCompressionPayload
	if err := json.Unmarshal([]byte(*req.Messages[1].Content.Text), &payload); err != nil {
		t.Fatal(err)
	}
	return payload
}

func canvasAgentCompressionTestRead(t *testing.T, store artifacts.ArtifactStore, scope artifacts.ArtifactScope, id string) []byte {
	t.Helper()
	exec := &AgentExecution{ReadResult: func(ctx context.Context, artifactID string, offset int) (AgentToolResult, error) {
		return readCanvasAgentResult(ctx, store, scope, artifactID, offset)
	}}
	var recovered bytes.Buffer
	offset := 0
	for {
		results, err := ExecuteAgentActions(context.Background(), exec, []AgentAction{{Name: "read_result", Arguments: map[string]any{"artifactId": id, "offset": offset}}})
		if err != nil || len(results) != 1 {
			t.Fatalf("recovery through consumer: results=%v err=%v", results, err)
		}
		page := results[0]
		text, ok := page["text"].(string)
		if !ok || len(text) > 4096 || page["artifactId"] != id || page["offset"] != offset {
			t.Fatalf("invalid recovery page: %v", page)
		}
		recovered.WriteString(text)
		next, ok := page["nextOffset"].(int)
		if !ok || next != offset+len(text) {
			t.Fatalf("invalid continuation offset: %v", page)
		}
		if page["done"] == true {
			break
		}
		if next <= offset {
			t.Fatal("recovery made no progress")
		}
		offset = next
	}
	return recovered.Bytes()
}

func canvasAgentCompressionTestEvidence(t *testing.T, store artifacts.ArtifactStore, rc planner.RunContext, summary *planner.Summary) canvasAgentCompressionEvidence {
	t.Helper()
	prefix := "Recovery evidence index (previews are incomplete): "
	if !strings.HasPrefix(summary.Note, prefix) {
		t.Fatalf("missing deterministic recovery index: %s", summary.Note)
	}
	var index canvasAgentCompressionReference
	if err := json.Unmarshal([]byte(strings.TrimPrefix(summary.Note, prefix)), &index); err != nil || index.ArtifactID == "" {
		t.Fatalf("invalid recovery index: %v %v", index, err)
	}
	scope := artifacts.ArtifactScope{TenantID: rc.Quadruple.TenantID, UserID: rc.Quadruple.UserID, SessionID: rc.Quadruple.SessionID, TaskID: "later-run"}
	data := canvasAgentCompressionTestRead(t, store, scope, index.ArtifactID)
	digest := sha256.Sum256(data)
	if index.Bytes != int64(len(data)) || index.SHA256 != hex.EncodeToString(digest[:]) || !strings.Contains(index.ReadResult, "artifactId="+index.ArtifactID) || !strings.Contains(index.ReadResult, "4096") {
		t.Fatalf("unverifiable recovery index: %+v", index)
	}
	var evidence canvasAgentCompressionEvidence
	if err := json.Unmarshal(data, &evidence); err != nil {
		t.Fatal(err)
	}
	return evidence
}

func TestCanvasAgentCompressionRunnerThird125KiBExchangeRecoverable(t *testing.T) {
	cfg := canvasAgentCompressionTestConfig(32768)
	store := canvasAgentCompressionTestStore(t)
	rc := canvasAgentCompressionTestContext()
	old := &planner.Summary{Goals: []string{"keep the original requirement"}, Facts: []string{"original prior fact"}, Note: "original note"}
	oldJSON, _ := json.Marshal(old)
	tr := &planner.Trajectory{Query: rc.Query, Summary: old, Steps: []planner.Step{
		{Action: map[string]any{"tool": "read", "sequence": 1}, Observation: "first read"},
		{Action: map[string]any{"tool": "read", "sequence": 2}, Observation: "second read"},
		{Action: map[string]any{"tool": "read_skill_file", "path": "full-script"}, LLMObservation: strings.Repeat("x", 125*1024) + "EXACT-TRAILING-RESOURCE-ID-9007199254740993", AssistantPreamble: "inspect the complete source", Error: "source not yet verified"},
		{Action: map[string]any{"tool": "inspect", "sequence": 4}, Observation: "later evidence must not disappear"},
		{Action: map[string]any{"tool": "read", "sequence": 5}, Observation: "latest protected exchange"},
	}}
	beforeSteps, _ := json.Marshal(tr.Steps)
	third, _ := json.Marshal(tr.Steps[2])
	client := &canvasAgentCompressionTestClient{complete: func(ctx context.Context, req llm.CompleteRequest, call int) (llm.CompleteResponse, error) {
		q, ok := identity.QuadrupleFrom(ctx)
		if !ok || q != rc.Quadruple {
			t.Fatal("maintenance lost governed run identity")
		}
		payload := canvasAgentCompressionTestPayload(t, req)
		if call != 1 || len(payload.Exchanges) != 4 || payload.Exchanges[2].Index != 3 || !strings.Contains(string(payload.Exchanges[3].Exchange), "later evidence must not disappear") {
			t.Fatalf("chronological prefix was narrowed: %+v", payload)
		}
		var ref canvasAgentCompressionReference
		if err := json.Unmarshal(payload.Exchanges[2].Exchange, &ref); err != nil || ref.ArtifactID == "" || ref.Bytes != int64(len(third)) || len(*req.Messages[1].Content.Text) >= 64*1024 {
			t.Fatalf("third oversized exchange was not projected: %+v %v", ref, err)
		}
		if strings.Contains(*req.Messages[1].Content.Text, "EXACT-TRAILING-RESOURCE-ID") {
			t.Fatal("oversized exchange leaked raw bytes into maintenance")
		}
		return llm.CompleteResponse{Content: canvasAgentCompressionTestSummary, FinishReason: "stop"}, nil
	}}
	runner := newCanvasAgentCompression(&assemble.Stack{LLM: client, Artifacts: store}, cfg)
	if err := runner.MaybeCompress(context.Background(), rc, tr); err != nil {
		t.Fatal(err)
	}
	if tr.Summary == old || tr.Summary.Coverage == nil || tr.Summary.Coverage.ThroughStep != 4 || client.calls != 1 {
		t.Fatalf("SDK checkpoint was not committed for the complete prefix: %+v", tr.Summary)
	}
	start, err := tr.ReplayStart()
	if err != nil || start != 4 || len(tr.Steps) != 5 {
		t.Fatalf("original history or protected tail changed: start=%d err=%v", start, err)
	}
	afterSteps, _ := json.Marshal(tr.Steps)
	afterOld, _ := json.Marshal(old)
	if !bytes.Equal(beforeSteps, afterSteps) || !bytes.Equal(oldJSON, afterOld) || tr.Query != rc.Query {
		t.Fatal("compression mutated original exchanges or the previous summary")
	}
	evidence := canvasAgentCompressionTestEvidence(t, store, rc, tr.Summary)
	scope := artifacts.ArtifactScope{TenantID: "tenant", UserID: "user", SessionID: "session"}
	found := false
	for _, ref := range evidence.References {
		if ref.Bytes != int64(len(third)) {
			continue
		}
		found = true
		recovered := canvasAgentCompressionTestRead(t, store, scope, ref.ArtifactID)
		digest := sha256.Sum256(recovered)
		if !bytes.Equal(recovered, third) || ref.SHA256 != hex.EncodeToString(digest[:]) {
			t.Fatal("recovery lost action/result/assistant/error or exact trailing bytes")
		}
	}
	if !found || evidence.ModelNote != "preserve outcomes and unresolved work" {
		t.Fatal("summary did not retain independently recoverable evidence")
	}
}

func TestCanvasAgentCompressionProjectsEveryOversizedExchangeField(t *testing.T) {
	big := strings.Repeat("完整证据", 14000)
	historicalBody, _ := json.Marshal(planner.Step{Action: map[string]any{"tool": "create_text_node", "content": big}, Observation: "historical execution failed", Error: "historical failure"})
	cases := map[string]planner.Step{
		"action":     {Action: map[string]any{"tool": "create_text_node", "content": big}, Observation: "node not created", AssistantPreamble: "create node", Error: "upstream rejected"},
		"assistant":  {Action: map[string]any{"tool": "read"}, AssistantPreamble: big, Observation: "read result"},
		"error":      {Action: map[string]any{"tool": "read"}, Error: big, Observation: "failed read"},
		"historical": {Historical: &planner.HistoricalStep{Version: 1, SourceRun: "previous-run", Index: 2, Kind: "call_tool", Body: historicalBody}},
	}
	for name, step := range cases {
		t.Run(name, func(t *testing.T) {
			store := canvasAgentCompressionTestStore(t)
			rc := canvasAgentCompressionTestContext()
			client := &canvasAgentCompressionTestClient{complete: func(_ context.Context, req llm.CompleteRequest, _ int) (llm.CompleteResponse, error) {
				payload := canvasAgentCompressionTestPayload(t, req)
				if len(payload.Exchanges) != 1 || strings.Contains(string(payload.Exchanges[0].Exchange), strings.Repeat("完整证据", 100)) {
					t.Fatal("large field was inlined or omitted instead of referencing the whole exchange")
				}
				return llm.CompleteResponse{Content: canvasAgentCompressionTestSummary, FinishReason: "stop"}, nil
			}}
			s := &canvasAgentSummariser{client: client, store: store, cfg: canvasAgentCompressionTestConfig(32768)}
			tr := &planner.Trajectory{Query: rc.Query, Steps: []planner.Step{step}}
			before, _ := tr.Serialize()
			summary, err := s.Summarise(context.Background(), rc, tr)
			if err != nil {
				t.Fatal(err)
			}
			evidence := canvasAgentCompressionTestEvidence(t, store, rc, summary)
			if len(evidence.References) != 1 {
				t.Fatalf("expected one whole exchange reference: %+v", evidence)
			}
			raw, _ := json.Marshal(step)
			scope := artifacts.ArtifactScope{TenantID: "tenant", UserID: "user", SessionID: "session"}
			if got := canvasAgentCompressionTestRead(t, store, scope, evidence.References[0].ArtifactID); !bytes.Equal(raw, got) {
				t.Fatal("whole serialized exchange not preserved")
			}
			after, _ := tr.Serialize()
			if !bytes.Equal(before, after) || tr.Summary != nil || summary.Coverage != nil {
				t.Fatal("summarizer modified trace or generated runtime coverage")
			}
		})
	}
}

func canvasAgentCompressionTestSteps(count int) []planner.Step {
	steps := make([]planner.Step, count)
	for i := range steps {
		steps[i] = planner.Step{Action: map[string]any{"sequence": i + 1, "tool": "read"}, Observation: fmt.Sprintf("verified result %d: %s", i+1, strings.Repeat("x", 3*1024))}
	}
	return steps
}

func TestCanvasAgentCompressionAccumulatesAllChronologicalChunks(t *testing.T) {
	store := canvasAgentCompressionTestStore(t)
	cfg := canvasAgentCompressionTestConfig(8192)
	rc := canvasAgentCompressionTestContext()
	tr := &planner.Trajectory{Query: rc.Query, Steps: canvasAgentCompressionTestSteps(11)}
	seen := 0
	client := &canvasAgentCompressionTestClient{complete: func(_ context.Context, req llm.CompleteRequest, call int) (llm.CompleteResponse, error) {
		payload := canvasAgentCompressionTestPayload(t, req)
		if len(payload.Exchanges) == 0 {
			t.Fatal("empty chunk consumed maintenance allowance")
		}
		if call > 1 {
			var prior planner.Summary
			if err := json.Unmarshal(payload.PreviousSummary, &prior); err != nil || len(prior.Facts) != 1 || prior.Facts[0] != fmt.Sprintf("verified through %d", seen) {
				t.Fatalf("later chunk did not receive cumulative narrative: %s", payload.PreviousSummary)
			}
		}
		for _, exchange := range payload.Exchanges {
			if exchange.Index != seen+1 || !strings.Contains(string(exchange.Exchange), fmt.Sprintf("verified result %d:", seen+1)) {
				t.Fatalf("exchange reordered, duplicated or swallowed: %d after %d", exchange.Index, seen)
			}
			seen++
		}
		body, _ := json.Marshal(map[string]any{"goals": []string{"finish the edit"}, "facts": []string{fmt.Sprintf("verified through %d", seen)}, "pending": []string{"verify latest edit"}, "last_output_digest": fmt.Sprintf("result %d verified", seen), "note": "cumulative narrative"})
		return llm.CompleteResponse{Content: string(body), FinishReason: "stop"}, nil
	}}
	s := &canvasAgentSummariser{client: client, store: store, cfg: cfg}
	_, _, budget, output, calls, err := s.limits(rc)
	if err != nil || output <= 0 || budget <= 0 || budget/4+output >= int(float64(8192)*(1-cfg.LLM.ContextWindowReserve)) || calls <= 0 {
		t.Fatalf("small-model limits not derived: budget=%d output=%d calls=%d err=%v", budget, output, calls, err)
	}
	// The existing SDK runner selects ten exchanges and protects the last one.
	if err := planner.NewCompressionRunner(s).MaybeCompress(context.Background(), rc, tr); err != nil {
		t.Fatal(err)
	}
	if seen != 10 || client.calls < 3 || tr.Summary.Coverage.ThroughStep != 10 || tr.Summary.LastOutputDigest != "result 10 verified" {
		t.Fatalf("partial chronological result published: seen=%d calls=%d summary=%+v", seen, client.calls, tr.Summary)
	}
}

func TestCanvasAgentCompressionFits120OrdinaryThreeKiBExchanges(t *testing.T) {
	store := canvasAgentCompressionTestStore(t)
	cfg := canvasAgentCompressionTestConfig(32768)
	rc := canvasAgentCompressionTestContext()
	tr := &planner.Trajectory{Query: rc.Query, Steps: canvasAgentCompressionTestSteps(121)}
	snapshot := llm.SnapshotFromConfig(cfg.LLM, cfg.Artifacts)
	seen := 0
	client := &canvasAgentCompressionTestClient{complete: func(_ context.Context, req llm.CompleteRequest, call int) (llm.CompleteResponse, error) {
		payload := canvasAgentCompressionTestPayload(t, req)
		if call > 16 || len(payload.Exchanges) == 0 {
			t.Fatal("ordinary evidence exhausted maintenance allowance")
		}
		input := llm.EstimateRequestTokenSections(req, snapshot.ModelProfiles[cfg.LLM.Model]).Total()
		safe := int(float64(32768)*(1-cfg.LLM.ContextWindowReserve)) - *req.MaxTokens
		payloadTokens := len(*req.Messages[1].Content.Text)/4 + 1
		if input >= safe || payloadTokens > safe/2 || len(*req.Messages[1].Content.Text) > 64*1024 || *req.MaxTokens <= 0 {
			t.Fatalf("maintenance exceeded half-input allowance: input=%d payload=%d safe=%d", input, payloadTokens, safe)
		}
		for _, exchange := range payload.Exchanges {
			if exchange.Index != seen+1 || !strings.Contains(string(exchange.Exchange), fmt.Sprintf("verified result %d:", seen+1)) {
				t.Fatalf("ordinary exchange lost or replaced despite fitting inline: %d after %d", exchange.Index, seen)
			}
			seen++
		}
		if call > 1 && !strings.Contains(string(payload.PreviousSummary), fmt.Sprintf("verified through %d", seen-len(payload.Exchanges))) {
			t.Fatal("normal history chunks lost cumulative state")
		}
		body, _ := json.Marshal(map[string]any{"goals": []string{"finish edit"}, "facts": []string{fmt.Sprintf("verified through %d", seen)}, "pending": []string{"verify latest"}, "last_output_digest": fmt.Sprintf("verified %d", seen), "note": "ordinary historical reads"})
		return llm.CompleteResponse{Content: string(body), FinishReason: "stop"}, nil
	}}
	if err := newCanvasAgentCompression(&assemble.Stack{LLM: client, Artifacts: store}, cfg).MaybeCompress(context.Background(), rc, tr); err != nil {
		t.Fatal(err)
	}
	if seen != 120 || client.calls < 2 || client.calls > 16 || tr.Summary.Coverage.ThroughStep != 120 || tr.Summary.LastOutputDigest != "verified 120" {
		t.Fatalf("ordinary history regression: seen=%d calls=%d summary=%+v", seen, client.calls, tr.Summary)
	}
}

func TestCanvasAgentCompressionNarrowsOutputAndSeparatesInvocationScopes(t *testing.T) {
	store := canvasAgentCompressionTestStore(t)
	cfg := canvasAgentCompressionTestConfig(8192)
	profileCap := 192
	profile := cfg.LLM.ModelProfiles[cfg.LLM.Model]
	profile.DefaultMaxTokens = &profileCap
	cfg.LLM.ModelProfiles[cfg.LLM.Model] = profile
	rc := canvasAgentCompressionTestContext()
	// The SDK exposes the override field but not its named construction type.
	if err := json.Unmarshal([]byte(`{"LLMOverrides":{"MaxTokens":128}}`), &rc); err != nil {
		t.Fatal(err)
	}
	parentCtx, parentScope, err := llm.EnsureAttemptScope(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	seenScopes := map[string]bool{parentScope.CallID: true}
	client := &canvasAgentCompressionTestClient{complete: func(ctx context.Context, req llm.CompleteRequest, _ int) (llm.CompleteResponse, error) {
		canvasAgentCompressionTestPayload(t, req)
		if *req.MaxTokens != 128 || req.ExternalGrant != nil {
			t.Fatalf("maintenance widened output or authority: %+v", req)
		}
		scope, ok := llm.AttemptScopeFrom(ctx)
		if !ok || scope == nil || scope.CallID == "" || seenScopes[scope.CallID] {
			t.Fatal("maintenance reused a planner or previous chunk invocation identity")
		}
		seenScopes[scope.CallID] = true
		return llm.CompleteResponse{Content: canvasAgentCompressionTestSummary, FinishReason: "stop"}, nil
	}}
	s := &canvasAgentSummariser{client: client, store: store, cfg: cfg}
	if _, _, _, output, _, err := s.limits(canvasAgentCompressionTestContext()); err != nil || output != profileCap {
		t.Fatalf("profile output cap was widened: output=%d err=%v", output, err)
	}
	tr := &planner.Trajectory{Query: rc.Query, Steps: canvasAgentCompressionTestSteps(11)}
	if err := planner.NewCompressionRunner(s).MaybeCompress(parentCtx, rc, tr); err != nil {
		t.Fatal(err)
	}
	if client.calls < 2 || len(seenScopes) != client.calls+1 {
		t.Fatal("multi-chunk maintenance did not receive distinct invocation scopes")
	}
	if scope, ok := llm.AttemptScopeFrom(parentCtx); !ok || scope != parentScope {
		t.Fatal("maintenance mutated the caller's invocation scope")
	}
}

func TestCanvasAgentCompressionRejectsUnsupportedExternalGrants(t *testing.T) {
	store := canvasAgentCompressionTestStore(t)
	client := &canvasAgentCompressionTestClient{complete: func(context.Context, llm.CompleteRequest, int) (llm.CompleteResponse, error) {
		t.Fatal("unsupported external-grant maintenance reached inference")
		return llm.CompleteResponse{}, nil
	}}
	s := &canvasAgentSummariser{client: client, store: store, cfg: canvasAgentCompressionTestConfig(32768)}
	for _, grant := range []json.RawMessage{json.RawMessage(`{}`), json.RawMessage(`{"LogicalCallID":"signed-call"}`), json.RawMessage(`invalid`)} {
		rc := canvasAgentCompressionTestContext()
		rc.ExternalGrant = grant
		tr := &planner.Trajectory{Query: rc.Query, Steps: canvasAgentCompressionTestSteps(3)}
		before, _ := tr.Serialize()
		summary, err := s.Summarise(context.Background(), rc, tr)
		after, _ := tr.Serialize()
		if !errors.Is(err, llm.ErrExternalGrantInvalid) || summary != nil || client.calls != 0 || !bytes.Equal(before, after) {
			t.Fatalf("external-grant maintenance did not fail closed: summary=%v err=%v", summary, err)
		}
	}
}

type canvasAgentCompressionFailingStore struct {
	artifacts.ArtifactStore
	kind string
	err  error
}

func (s canvasAgentCompressionFailingStore) PutBytes(ctx context.Context, scope artifacts.ArtifactScope, data []byte, opts artifacts.PutOpts) (artifacts.ArtifactRef, error) {
	if s.kind == "" || opts.Source["kind"] == s.kind {
		return artifacts.ArtifactRef{}, s.err
	}
	return s.ArtifactStore.PutBytes(ctx, scope, data, opts)
}

func TestCanvasAgentCompressionFailureNeverPublishesPartialCheckpoint(t *testing.T) {
	boom := errors.New("scripted model failure")
	for _, scenario := range []string{"store scope failure", "index save failure", "midway model failure", "midway cancel", "length", "error", "content_filter", "tool_calls", "tool call payload", "non JSON", "missing field", "null field", "null entry", "unknown field", "duplicate field", "case variant field", "trailing JSON", "maintenance limit"} {
		t.Run(scenario, func(t *testing.T) {
			store := canvasAgentCompressionTestStore(t)
			var usedStore artifacts.ArtifactStore = store
			if scenario == "store scope failure" || scenario == "index save failure" {
				kind := ""
				if scenario == "index save failure" {
					kind = "evidence-index"
				}
				usedStore = canvasAgentCompressionFailingStore{ArtifactStore: store, kind: kind, err: artifacts.ErrScopeMismatch}
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			rc := canvasAgentCompressionTestContext()
			cfg := canvasAgentCompressionTestConfig(8192)
			count := 10
			if scenario == "maintenance limit" {
				count = 80
			}
			old := &planner.Summary{Facts: []string{"do not replace this on failure"}, Note: "original checkpoint"}
			tr := &planner.Trajectory{Query: rc.Query, Summary: old, Steps: canvasAgentCompressionTestSteps(count)}
			if scenario == "store scope failure" {
				tr.Steps[0].LLMObservation = strings.Repeat("evidence requiring a reference ", 5000)
			}
			digest, err := tr.PrefixDigest(1)
			if err != nil {
				t.Fatal(err)
			}
			old.Coverage = &planner.SummaryCoverage{Version: 1, Generation: 1, ThroughStep: 1, PrefixDigest: digest}
			before, _ := tr.Serialize()
			client := &canvasAgentCompressionTestClient{complete: func(_ context.Context, req llm.CompleteRequest, call int) (llm.CompleteResponse, error) {
				canvasAgentCompressionTestPayload(t, req)
				response := llm.CompleteResponse{Content: canvasAgentCompressionTestSummary, FinishReason: "stop"}
				if call != 2 {
					return response, nil
				}
				switch scenario {
				case "midway model failure":
					return llm.CompleteResponse{}, boom
				case "midway cancel":
					cancel()
				case "length", "error", "content_filter", "tool_calls":
					response.FinishReason = scenario
				case "tool call payload":
					response.ToolCalls = []llm.ToolCallStructured{{ID: "unexpected", Name: "read", Args: json.RawMessage(`{}`)}}
				case "non JSON":
					response.Content = "partial summary, not JSON"
				case "missing field":
					response.Content = `{"goals":[],"facts":["partial"],"pending":[],"last_output_digest":"partial"}`
				case "null field":
					response.Content = strings.Replace(canvasAgentCompressionTestSummary, `"pending":["verify the latest edit"]`, `"pending":null`, 1)
				case "null entry":
					response.Content = strings.Replace(canvasAgentCompressionTestSummary, `"pending":["verify the latest edit"]`, `"pending":[null]`, 1)
				case "unknown field":
					response.Content = strings.TrimSuffix(canvasAgentCompressionTestSummary, "}") + `,"coverage":{}}`
				case "duplicate field":
					response.Content = strings.TrimSuffix(canvasAgentCompressionTestSummary, "}") + `,"facts":["contradictory duplicate"]}`
				case "case variant field":
					response.Content = strings.Replace(canvasAgentCompressionTestSummary, `"facts":`, `"Facts":`, 1)
				case "trailing JSON":
					response.Content += `{}`
				}
				return response, nil
			}}
			err = newCanvasAgentCompression(&assemble.Stack{LLM: client, Artifacts: usedStore}, cfg).MaybeCompress(ctx, rc, tr)
			if err == nil || tr.Summary != old {
				t.Fatalf("failed maintenance published a candidate: err=%v summary=%+v calls=%d", err, tr.Summary, client.calls)
			}
			after, _ := tr.Serialize()
			if !bytes.Equal(before, after) {
				t.Fatal("failed maintenance mutated original trace or old summary")
			}
			if scenario == "store scope failure" && (!errors.Is(err, artifacts.ErrScopeMismatch) || client.calls != 0) {
				t.Fatalf("scope failure was swallowed: %v calls=%d", err, client.calls)
			}
			if scenario == "index save failure" && !errors.Is(err, artifacts.ErrScopeMismatch) {
				t.Fatalf("index write failure was swallowed: %v", err)
			}
			if scenario == "midway model failure" && !errors.Is(err, boom) {
				t.Fatalf("model error lost: %v", err)
			}
			if scenario == "midway cancel" && !errors.Is(err, context.Canceled) {
				t.Fatalf("cancellation lost: %v", err)
			}
			if scenario == "duplicate field" || scenario == "case variant field" || scenario == "error" || scenario == "tool_calls" || scenario == "tool call payload" {
				if !errors.Is(err, errCanvasAgentCompressionIncomplete) || client.calls != 2 {
					t.Fatalf("invalid model completion did not reach the consumer as an explicit rejection: %v calls=%d", err, client.calls)
				}
			}
			if scenario == "maintenance limit" && (!errors.Is(err, errCanvasAgentCompressionCapacity) || client.calls != 16) {
				t.Fatalf("default maintenance allowance not enforced: %v calls=%d", err, client.calls)
			}
		})
	}
}

func TestCanvasAgentCompressionProjectsLargeNarrativesAndBoundsEvidenceAncestry(t *testing.T) {
	store := canvasAgentCompressionTestStore(t)
	rc := canvasAgentCompressionTestContext()
	rc.Query = strings.Repeat("query requirement ", 9000)
	rc.Goal = strings.Repeat("goal constraint ", 9000)
	old := &planner.Summary{Facts: []string{strings.Repeat("prior source fact ", 9000)}, Note: "original prior note"}
	oldJSON, _ := json.Marshal(old)
	client := &canvasAgentCompressionTestClient{complete: func(_ context.Context, req llm.CompleteRequest, call int) (llm.CompleteResponse, error) {
		payload := canvasAgentCompressionTestPayload(t, req)
		if call == 1 {
			for name, raw := range map[string]json.RawMessage{"query": payload.Query, "goal": payload.Goal, "prior": payload.PreviousSummary} {
				var ref canvasAgentCompressionReference
				if err := json.Unmarshal(raw, &ref); err != nil || ref.ArtifactID == "" || ref.Bytes < 100000 {
					t.Fatalf("large %s was clipped instead of recoverably referenced: %s", name, raw)
				}
			}
		}
		return llm.CompleteResponse{Content: canvasAgentCompressionTestSummary, FinishReason: "stop"}, nil
	}}
	s := &canvasAgentSummariser{client: client, store: store, cfg: canvasAgentCompressionTestConfig(32768)}
	previous := old
	var firstEvidence canvasAgentCompressionEvidence
	for round := range 5 {
		tr := &planner.Trajectory{Query: rc.Query, Summary: previous, Steps: []planner.Step{{Action: map[string]any{"round": round}, Observation: "verified new evidence"}}}
		next, err := s.Summarise(context.Background(), rc, tr)
		if err != nil {
			t.Fatal(err)
		}
		if len(next.Note) > 1024 || strings.Count(next.Note, `"artifactId":`) != 1 {
			t.Fatalf("repeated compression inflated the narrative evidence list: %d bytes", len(next.Note))
		}
		evidence := canvasAgentCompressionTestEvidence(t, store, rc, next)
		if round == 0 {
			firstEvidence = evidence
		}
		previous = next
	}
	scope := artifacts.ArtifactScope{TenantID: "tenant", UserID: "user", SessionID: "session"}
	// Follow each immutable parent-summary reference to the original oversized
	// prior summary, rather than trusting the model to preserve recovery IDs.
	for range 5 {
		evidence := canvasAgentCompressionTestEvidence(t, store, rc, previous)
		found := false
		for _, ref := range evidence.References {
			metadata, ok, err := store.GetRef(context.Background(), scope, ref.ArtifactID)
			if err != nil || !ok {
				t.Fatalf("parent reference unavailable: %v", err)
			}
			if metadata.Source["kind"] != "parent-summary" {
				continue
			}
			found = true
			raw := canvasAgentCompressionTestRead(t, store, scope, ref.ArtifactID)
			var parent planner.Summary
			if err := json.Unmarshal(raw, &parent); err != nil {
				t.Fatal(err)
			}
			previous = &parent
			break
		}
		if !found {
			t.Fatal("evidence ancestry chain was silently broken")
		}
	}
	recoveredOld, _ := json.Marshal(previous)
	afterOld, _ := json.Marshal(old)
	if !bytes.Equal(recoveredOld, oldJSON) || !bytes.Equal(afterOld, oldJSON) || len(firstEvidence.References) < 3 {
		t.Fatal("large original prior summary was mutated or lost")
	}
}

func TestCanvasAgentCompressionReasoningModelHasBoundedOutputHeadroom(t *testing.T) {
	store := canvasAgentCompressionTestStore(t)
	cfg := canvasAgentCompressionTestConfig(32768)
	profile := cfg.LLM.ModelProfiles[cfg.LLM.Model]
	profile.ReasoningEffort = "high"
	cfg.LLM.ModelProfiles[cfg.LLM.Model] = profile
	rc := canvasAgentCompressionTestContext()
	tr := &planner.Trajectory{Query: rc.Query, Steps: canvasAgentCompressionTestSteps(121)}
	client := &canvasAgentCompressionTestClient{complete: func(_ context.Context, req llm.CompleteRequest, _ int) (llm.CompleteResponse, error) {
		canvasAgentCompressionTestPayload(t, req)
		// A reasoning provider counts private reasoning and visible JSON against
		// the same output allowance; an exhausted response cannot be committed.
		if *req.MaxTokens < 4096 || !req.ReasoningEffortExplicit || req.ReasoningEffort != llm.ReasoningLow {
			return llm.CompleteResponse{Content: `{"goals":[`, FinishReason: "length"}, nil
		}
		snapshot := llm.SnapshotFromConfig(cfg.LLM, cfg.Artifacts)
		input := llm.EstimateRequestTokenSections(req, snapshot.ModelProfiles[cfg.LLM.Model]).Total()
		if input+*req.MaxTokens >= int(float64(profile.ContextWindowTokens)*(1-cfg.LLM.ContextWindowReserve)) {
			t.Fatal("summary output reservation overcommitted the model window")
		}
		return llm.CompleteResponse{Content: canvasAgentCompressionTestSummary, FinishReason: "stop"}, nil
	}}
	if err := newCanvasAgentCompression(&assemble.Stack{LLM: client, Artifacts: store}, cfg).MaybeCompress(context.Background(), rc, tr); err != nil {
		t.Fatalf("reasoning summary exhausted before a complete checkpoint: %v", err)
	}
	if client.calls < 2 || tr.Summary == nil || tr.Summary.Coverage.ThroughStep != 120 {
		t.Fatal("multi-chunk summary did not complete")
	}
	if cfg.LLM.ModelProfiles[cfg.LLM.Model].ReasoningEffort != "high" {
		t.Fatal("maintenance changed the planner reasoning profile")
	}
}
