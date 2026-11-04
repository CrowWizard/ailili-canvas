package service

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"math"
	"net/http"
	"regexp"
	"time"

	"github.com/CrowWizard/canvas/model"
	"github.com/hurtener/Harbor/sdk/config"
	"github.com/hurtener/Harbor/sdk/llm"
)

// Only this private marker suppresses a second runtime record. Unwrap preserves
// the SDK sentinel and the complete error chain seen by callers.
type canvasAgentLoggedFailure struct{ err error }

func (e *canvasAgentLoggedFailure) Error() string { return e.err.Error() }
func (e *canvasAgentLoggedFailure) Unwrap() error { return e.err }

type canvasAgentDiagnosticClient struct {
	inner llm.LLMClient
	exec  *AgentExecution
	ch    model.ModelChannel
	cfg   *config.Config
}

func newCanvasAgentDiagnosticClient(inner llm.LLMClient, exec *AgentExecution, ch model.ModelChannel, cfg *config.Config) llm.LLMClient {
	return &canvasAgentDiagnosticClient{inner: inner, exec: exec, ch: ch, cfg: cfg}
}

func (c *canvasAgentDiagnosticClient) Complete(ctx context.Context, req llm.CompleteRequest) (llm.CompleteResponse, error) {
	started := time.Now()
	observed := req
	scope := "sdk_request_before_preparation"
	if rebuild := req.RebuildMessages; rebuild != nil {
		req.RebuildMessages = func() ([]llm.ChatMessage, error) {
			messages, err := rebuild()
			if err == nil {
				observed.Messages = messages
				scope = "rebuild_candidate"
			}
			return messages, err
		}
	}
	response, err := c.inner.Complete(ctx, req)
	if err == nil || canvasAgentLocalGuardCode(err) == "" || canvasAgentFailureWasLogged(err) {
		return response, err
	}
	writeCanvasAgentFailure(c.exec, c.ch, c.cfg, &observed, scope, "llm.complete.local_guard", err, time.Since(started).Milliseconds())
	return response, &canvasAgentLoggedFailure{err: err}
}

func (c *canvasAgentDiagnosticClient) Close(ctx context.Context) error {
	return c.inner.Close(ctx)
}

func canvasAgentFailureWasLogged(err error) bool {
	var logged *canvasAgentLoggedFailure
	return errors.As(err, &logged)
}

func canvasAgentLocalGuardCode(err error) string {
	for _, guard := range []struct {
		err  error
		code string
	}{
		{llm.ErrContextWindowExceeded, "ErrContextWindowExceeded"},
		{llm.ErrContextLeak, "ErrContextLeak"},
		{llm.ErrUnsupportedModel, "ErrUnsupportedModel"},
		{llm.ErrInvalidConfig, "ErrInvalidConfig"},
	} {
		if errors.Is(err, guard.err) {
			return guard.code
		}
	}
	// Harbor v1.32.1 does not re-export ErrCompactionNoProgress. Match only
	// its exact original leaf, never a substring in an upstream error.
	if canvasAgentCompactionLeaf(err) {
		return "ErrCompactionNoProgress"
	}
	return ""
}

func canvasAgentCompactionLeaf(err error) bool {
	if err == nil {
		return false
	}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		for _, child := range joined.Unwrap() {
			if canvasAgentCompactionLeaf(child) {
				return true
			}
		}
		return false
	}
	if child := errors.Unwrap(err); child != nil {
		return canvasAgentCompactionLeaf(child)
	}
	return err.Error() == "llm: compaction did not reduce input"
}

func logCanvasAgentRuntimeFailure(exec *AgentExecution, ch model.ModelChannel, cfg *config.Config, err error) {
	if err == nil || canvasAgentFailureWasLogged(err) {
		return
	}
	writeCanvasAgentFailure(exec, ch, cfg, nil, "unavailable_no_complete_request", "runtime", err, 0)
}

type canvasAgentFailureDiagnostic struct {
	Stage                          string                    `json:"stage"`
	ErrorCode                      string                    `json:"errorCode"`
	RunID                          string                    `json:"runId"`
	SessionID                      string                    `json:"sessionId"`
	UserID                         string                    `json:"userId"`
	UserDisplayName                string                    `json:"userDisplayName"`
	Model                          string                    `json:"model"`
	ChannelID                      string                    `json:"channelId"`
	ChannelName                    string                    `json:"channelName"`
	LocalRejection                 bool                      `json:"localRejection"`
	LocalStatus                    int                       `json:"localStatus"`
	StatusMeaning                  string                    `json:"statusMeaning"`
	UpstreamRequestSent            *bool                     `json:"upstreamRequestSent"`
	UpstreamRequestSentKnown       bool                      `json:"upstreamRequestSentKnown"`
	UpstreamRequestScope           string                    `json:"upstreamRequestScope"`
	UpstreamStatus                 *int                      `json:"upstreamStatus"`
	ParameterScope                 string                    `json:"parameterScope"`
	EstimateScope                  string                    `json:"estimateScope"`
	ConfigKnown                    bool                      `json:"configKnown"`
	ProfileKnown                   bool                      `json:"profileKnown"`
	ContextWindowTokens            *int                      `json:"contextWindowTokens"`
	ContextWindowReserve           *float64                  `json:"contextWindowReserve"`
	ReserveTokens                  *int                      `json:"reserveTokens"`
	RequestMaxTokens               *int                      `json:"requestMaxTokens"`
	ProfileDefaultMaxTokens        *int                      `json:"profileDefaultMaxTokens"`
	OutputLimitKnown               bool                      `json:"outputLimitKnown"`
	OutputReserve                  *int                      `json:"outputReserve"`
	OutputReservationForComparison *int                      `json:"outputReservationForComparison"`
	InputLimitExclusive            *int                      `json:"inputLimitExclusive"`
	SDKAdmissionLimitExclusive     *int                      `json:"sdkAdmissionLimitExclusive"`
	InputLimitFormula              string                    `json:"inputLimitFormula"`
	EstimatedInputTokens           *int                      `json:"estimatedInputTokens"`
	EstimatedInputTokensKnown      bool                      `json:"estimatedInputTokensKnown"`
	Sections                       *llm.RequestTokenSections `json:"estimatedInputTokenSections"`
	Comparison                     string                    `json:"comparison"`
	CapacityExceeded               *bool                     `json:"capacityExceeded"`
	ErrorChain                     []string                  `json:"errorChain"`
}

// URL locations are not useful for this local decision. In addition to the
// existing credential sanitizer, omit every URL, including credential-free
// URLs in messages, provider extras, and wrapped error strings.
var canvasAgentDiagnosticURL = regexp.MustCompile(`(?i)\b[a-z][a-z0-9+.-]*://[^\s"<>\\]+`)

func canvasAgentDiagnosticText(capture *canvasAgentInferenceLog, text string) string {
	return canvasAgentDiagnosticURL.ReplaceAllString(capture.sanitize(text), "[redacted URL]")
}

func writeCanvasAgentFailure(exec *AgentExecution, ch model.ModelChannel, cfg *config.Config, req *llm.CompleteRequest, scope, stage string, err error, durationMS int64) {
	capture := newCanvasAgentInferenceLog(exec, ch)
	if cfg != nil {
		capture.addSecret(cfg.LLM.APIKey)
		capture.addSecret(cfg.LLM.BaseURL)
		capture.addSecretURL(cfg.LLM.BaseURL)
	}
	d := canvasAgentFailureDiagnostic{
		Stage: stage, ErrorCode: canvasAgentLocalGuardCode(err),
		RunID: capture.runID, SessionID: capture.sessionID, Model: capture.model,
		ChannelID: ch.ID, ChannelName: ch.Name, LocalStatus: http.StatusInternalServerError,
		StatusMeaning:  "local diagnostic classification; not an upstream HTTP status",
		ParameterScope: "configured_static_profile", EstimateScope: scope,
		InputLimitFormula: "contextWindowTokens - ceil(contextWindowTokens * contextWindowReserve) - outputReservationForComparison",
		Comparison:        "estimatedInputTokens >= sdkAdmissionLimitExclusive (max(0, inputLimitExclusive))",
	}
	if exec != nil {
		d.UserID, d.UserDisplayName = exec.User.ID, firstNonEmpty(exec.User.DisplayName, exec.User.Username)
	}
	if d.ErrorCode == "" {
		d.ErrorCode = "RuntimeFailure"
	} else {
		d.LocalStatus = http.StatusBadRequest
	}
	if req != nil {
		d.LocalRejection = true
		sent := false
		d.UpstreamRequestSent, d.UpstreamRequestSentKnown = &sent, true
		d.UpstreamRequestScope = "rejected_candidate_only; excludes earlier attempts and maintenance"
		d.RequestMaxTokens = req.MaxTokens
		if req.Model != "" {
			d.Model = req.Model
		}
	}
	if cfg != nil {
		d.ConfigKnown = true
		if req == nil || req.Model == "" {
			d.Model = cfg.LLM.Model
		}
		reserve := cfg.LLM.ContextWindowReserve
		// Open defaults a zero reserve to five percent; this is the SDK's
		// existing resolved default, not a change to the configured policy.
		if reserve == 0 {
			reserve = 0.05
		}
		if !math.IsNaN(reserve) && !math.IsInf(reserve, 0) {
			d.ContextWindowReserve = &reserve
		}
		snapshot := llm.SnapshotFromConfig(cfg.LLM, cfg.Artifacts)
		if profile, found := snapshot.ModelProfiles[d.Model]; found {
			d.ProfileKnown = true
			window := profile.ContextWindowTokens
			d.ContextWindowTokens = &window
			d.ProfileDefaultMaxTokens = profile.DefaultMaxTokens
			output := d.RequestMaxTokens
			if output == nil {
				output = profile.DefaultMaxTokens
			}
			d.OutputLimitKnown, d.OutputReserve = output != nil, output
			if req != nil {
				sections := llm.EstimateRequestTokenSections(*req, profile)
				estimated := sections.Total()
				d.Sections, d.EstimatedInputTokens, d.EstimatedInputTokensKnown = &sections, &estimated, true
				if window > 0 && d.ContextWindowReserve != nil && reserve >= 0 && reserve < 1 && (output == nil || *output > 0) {
					marginFloat := math.Ceil(float64(window) * reserve)
					margin := window
					if marginFloat < float64(window) {
						margin = int(marginFloat)
					}
					reserved := 0
					if output != nil {
						reserved = *output
					}
					limit := window - margin - reserved
					admissionLimit := max(0, limit)
					exceeded := estimated >= admissionLimit
					d.ReserveTokens, d.OutputReservationForComparison = &margin, &reserved
					d.InputLimitExclusive, d.SDKAdmissionLimitExclusive, d.CapacityExceeded = &limit, &admissionLimit, &exceeded
				}
			}
		}
	}

	requestBody := ""
	if req != nil {
		// Functions and signed execution authority are deliberately excluded.
		// This is the canonical SDK input/candidate, never an outbound wire body.
		body := struct {
			Model                   string
			Messages                []llm.ChatMessage
			Tools                   []llm.ToolDeclaration
			ToolChoice              string
			ParallelToolCalls       bool
			ResponseFormat          *llm.ResponseFormat
			Stream                  bool
			Temperature             *float32
			MaxTokens               *int
			Stops                   []string
			ReasoningEffort         llm.ReasoningEffort
			ReasoningEffortExplicit bool
			Extra                   map[string]any
		}{req.Model, req.Messages, req.Tools, req.ToolChoice, req.ParallelToolCalls, req.ResponseFormat, req.Stream, req.Temperature, req.MaxTokens, req.Stops, req.ReasoningEffort, req.ReasoningEffortExplicit, req.Extra}
		raw, encodeErr := json.Marshal(body)
		if encodeErr == nil {
			var payload any
			if json.Unmarshal(raw, &payload) == nil {
				capture.collectSecrets(payload)
			}
			header := "canvas_agent_canonical_request: upstreamRequestSent=false; estimateScope=" + scope + "; callbacks/execution authority omitted\nbody:\n"
			requestBody = header + canvasInferenceBoundedText(canvasAgentDiagnosticText(capture, string(raw)), canvasInferenceLogLimit-len(header))
		} else {
			requestBody = "canvas_agent_canonical_request: upstreamRequestSent=false; body unavailable: " + canvasInferenceBoundedText(canvasAgentDiagnosticText(capture, encodeErr.Error()), canvasInferenceLogLimit/4)
		}
	}
	appendCanvasAgentErrorChain(&d.ErrorChain, err, capture)
	encoded, _ := json.Marshal(d)
	metadata := canvasInferenceBoundedText(canvasAgentDiagnosticText(capture, string(encoded)), canvasInferenceLogLimit)
	// No canonical prompt, schema, tool arguments, or response body on stdout.
	log.Printf("canvas_agent_failure %s", metadata)
	SaveAICallLog(AICallLogInput{
		UserID: canvasAgentDiagnosticText(capture, d.UserID), UserDisplayName: canvasAgentDiagnosticText(capture, d.UserDisplayName),
		Endpoint: "canvas-agent/local-diagnostic", Method: "LOCAL", Model: canvasAgentDiagnosticText(capture, d.Model),
		ChannelID: canvasAgentDiagnosticText(capture, ch.ID), ChannelName: canvasAgentDiagnosticText(capture, ch.Name),
		Status: d.LocalStatus, DurationMs: durationMS, RequestBody: requestBody,
		ResponseBody: metadata,
		Error:        canvasInferenceBoundedText(canvasAgentDiagnosticText(capture, err.Error()), aiLogErrorTextLimit),
	})
}

func appendCanvasAgentErrorChain(chain *[]string, err error, capture *canvasAgentInferenceLog) {
	if err == nil {
		return
	}
	*chain = append(*chain, canvasInferenceBoundedText(canvasAgentDiagnosticText(capture, err.Error()), aiLogErrorTextLimit))
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		for _, child := range joined.Unwrap() {
			appendCanvasAgentErrorChain(chain, child, capture)
		}
	} else {
		appendCanvasAgentErrorChain(chain, errors.Unwrap(err), capture)
	}
}
