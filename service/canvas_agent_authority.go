package service

import (
	"context"
	"errors"

	"github.com/hurtener/Harbor/sdk/planner"
	"github.com/hurtener/Harbor/sdk/steering"
)

// canvasAgentExecutor narrows Harbor's dispatch authority to the one application batch tool.
// The underlying SDK still owns execution, approvals, checkpoints and the model loop.
type canvasAgentExecutor struct{ delegate steering.ToolExecutor }

func (e canvasAgentExecutor) ExecuteDecision(ctx context.Context, rc planner.RunContext, decision planner.Decision) (any, any, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	switch d := decision.(type) {
	case planner.CallTool:
		if d.Tool != canvasAgentBatchTool {
			return nil, nil, errors.New("canvas Agent cannot dispatch tools outside canvas_actions")
		}
	default:
		return nil, nil, errors.New("canvas Agent cannot dispatch Harbor background task controls")
	}
	return e.delegate.ExecuteDecision(ctx, rc, decision)
}

// Harbor's ReAct adds synthetic task controls independently of catalog visibility.
// Their declarations are removed at the authorized inference boundary for this application.
func restrictCanvasAgentToolDeclarations(input map[string]any) {
	declarations, _ := input["tools"].([]any)
	filtered := make([]any, 0, 1)
	for _, raw := range declarations {
		entry, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		if fn, ok := entry["function"].(map[string]any); ok {
			if agentString(fn["name"]) == canvasAgentBatchTool {
				filtered = append(filtered, entry)
			}
			continue
		}
		for _, field := range []string{"functionDeclarations", "function_declarations"} {
			if functions, ok := entry[field].([]any); ok {
				kept := make([]any, 0, 1)
				for _, item := range functions {
					function, _ := item.(map[string]any)
					if agentString(function["name"]) == canvasAgentBatchTool {
						kept = append(kept, function)
					}
				}
				if len(kept) > 0 {
					entry[field] = kept
					filtered = append(filtered, entry)
				}
			}
		}
	}
	if len(filtered) > 0 {
		input["tools"] = filtered
	} else {
		delete(input, "tools")
		delete(input, "tool_choice")
		delete(input, "toolConfig")
	}
}
