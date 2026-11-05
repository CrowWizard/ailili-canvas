package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
)

const maxCanvasAgentActions = 12

var canvasAgentActionNames = []string{
	"get_canvas_summary", "get_selected_nodes", "get_node", "get_upstream_nodes", "get_downstream_nodes", "get_connected_nodes",
	"read_skill", "read_skill_file", "get_generation_config", "get_generation_task", "set_agent_state", "update_plan",
	"read_result",
	"create_primary_script_node", "create_text_node", "update_text_node", "update_node", "delete_node", "create_connection", "delete_connection",
	"create_group", "arrange_nodes", "generate_image", "edit_image", "generate_video", "generate_audio", "get_media_task_status",
}

var canvasAgentActionFields = map[string]map[string]bool{
	"get_canvas_summary": {}, "get_selected_nodes": {}, "get_generation_config": {},
	"get_node": {"nodeId": true}, "get_upstream_nodes": {"nodeId": true}, "get_downstream_nodes": {"nodeId": true}, "get_connected_nodes": {"nodeId": true},
	"read_skill": {"skillId": true}, "read_skill_file": {"skillId": true, "path": true},
	"read_result":         {"artifactId": true, "offset": true},
	"get_generation_task": {"nodeId": true}, "get_media_task_status": {"nodeId": true},
	"set_agent_state":            {"phase": true, "brief": true, "targetDurationSeconds": true, "approvedPlan": true, "approvedNodeIds": true, "referenceNodeIds": true},
	"update_plan":                {"plan": true, "explanation": true},
	"create_primary_script_node": {"title": true, "content": true, "sourceNodeIds": true, "projectTitle": true},
	"create_text_node":           {"title": true, "content": true, "sourceNodeIds": true},
	"update_text_node":           {"nodeId": true, "title": true, "content": true}, "update_node": {"nodeId": true, "title": true},
	"delete_node": {"nodeId": true}, "create_connection": {"fromNodeId": true, "toNodeId": true}, "delete_connection": {"connectionId": true},
	"create_group": {"title": true, "nodeIds": true}, "arrange_nodes": {"nodeIds": true},
	"generate_image": {"prompt": true, "title": true, "sourceNodeIds": true, "size": true, "count": true, "planItemId": true},
	"edit_image":     {"prompt": true, "title": true, "sourceNodeIds": true, "size": true, "count": true, "planItemId": true},
	"generate_video": {"prompt": true, "title": true, "sourceNodeIds": true, "size": true, "seconds": true, "generateAudio": true, "planItemId": true},
	"generate_audio": {"prompt": true, "title": true, "sourceNodeIds": true, "voice": true, "instructions": true, "referenceMode": true, "seedAudioReferenceNodeIds": true, "planItemId": true},
}

var canvasAgentPhases = map[string]bool{"intake": true, "concept": true, "script": true, "breakdown": true, "references": true, "storyboard": true, "video": true, "audio": true, "review": true, "complete": true}

// CanvasAgentToolDefinitions is the server-owned tool schema used by Harbor model adapters.
func CanvasAgentToolDefinitions() []map[string]any {
	required := map[string][]string{
		"get_node": {"nodeId"}, "get_upstream_nodes": {"nodeId"}, "get_downstream_nodes": {"nodeId"}, "get_connected_nodes": {"nodeId"},
		"read_skill": {"skillId"}, "read_skill_file": {"skillId", "path"}, "get_generation_task": {"nodeId"}, "get_media_task_status": {"nodeId"},
		"read_result":     {"artifactId"},
		"set_agent_state": {"phase"}, "create_primary_script_node": {"title", "content", "projectTitle"}, "create_text_node": {"title", "content"},
		"update_plan":      {"plan"},
		"update_text_node": {"nodeId"}, "update_node": {"nodeId", "title"}, "delete_node": {"nodeId"}, "create_connection": {"fromNodeId", "toNodeId"},
		"delete_connection": {"connectionId"}, "create_group": {"nodeIds"}, "generate_image": {"prompt", "sourceNodeIds"}, "edit_image": {"prompt", "sourceNodeIds"},
		"generate_video": {"prompt", "sourceNodeIds"}, "generate_audio": {"prompt", "sourceNodeIds"},
	}
	result := make([]map[string]any, 0, len(canvasAgentActionNames))
	for _, name := range canvasAgentActionNames {
		props := map[string]any{}
		for field := range canvasAgentActionFields[name] {
			props[field] = map[string]any{"type": "string"}
		}
		for _, field := range []string{"sourceNodeIds", "approvedNodeIds", "referenceNodeIds", "seedAudioReferenceNodeIds", "nodeIds"} {
			if canvasAgentActionFields[name][field] {
				props[field] = map[string]any{"type": "array", "items": map[string]any{"type": "string"}}
			}
		}
		for _, field := range []string{"count", "targetDurationSeconds", "seconds"} {
			if canvasAgentActionFields[name][field] {
				props[field] = map[string]any{"type": "number"}
			}
		}
		for _, field := range []string{"generateAudio"} {
			if canvasAgentActionFields[name][field] {
				props[field] = map[string]any{"type": "boolean"}
			}
		}
		if name == "read_result" {
			props["offset"] = map[string]any{"type": "integer", "minimum": 0}
		}
		if name == "update_plan" {
			props["plan"] = canvasAgentPlanSchema()
			props["explanation"] = map[string]any{"type": "string", "maxLength": maxCanvasAgentPlanExplanation}
		}
		if name == "generate_audio" {
			props["referenceMode"] = map[string]any{"type": "string", "enum": []string{"free", "voice", "audio", "image"}, "description": "Seed-Audio only: free generation, one speaker ID, 1–3 ordered audio references, or one image; reference types cannot be mixed."}
			props["seedAudioReferenceNodeIds"] = map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "maxItems": 3, "uniqueItems": true, "description": "Explicit ordered Seed-Audio media references, each included in sourceNodeIds. Audio order defines @音频1–3. Source connections alone never select Seed references."}
			props["prompt"] = map[string]any{"type": "string", "description": "TTS: exact spoken text. Seed-Audio: sound scene description with approved dialogue copied verbatim inside quotes; may include effects, ambience and timing."}
			props["voice"] = map[string]any{"type": "string", "description": "Explicit voice override; for Seed-Audio use a real speaker ID and select voice mode. Omit to preserve the configured voice."}
		}
		result = append(result, map[string]any{"type": "function", "function": map[string]any{"name": name, "description": "Canvas agent action", "parameters": map[string]any{"type": "object", "properties": props, "required": required[name], "additionalProperties": false}}})
	}
	return result
}

// ExecuteAgentActions validates the complete batch before changing Project or calling an upstream provider.
func ExecuteAgentActions(ctx context.Context, exec *AgentExecution, actions []AgentAction) ([]AgentToolResult, error) {
	if exec == nil {
		return nil, errors.New("agent execution is required")
	}
	normalized, err := normalizeCanvasAgentActions(actions)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	results := make([]AgentToolResult, 0, len(normalized))
	step := 0
	lineage := exec.RunID
	if exec.Checkpoint != nil {
		step = exec.Checkpoint.CurrentStep
		if step <= 0 {
			step = exec.Checkpoint.LastCompletedStep + 1
		}
		if exec.Checkpoint.LineageID != "" {
			lineage = exec.Checkpoint.LineageID
		}
	}
	for sequence, action := range normalized {
		if err := ctx.Err(); err != nil {
			return results, err
		}
		key := canvasAgentActionKey(lineage, step, sequence, action)
		action.ID = key
		if exec.Checkpoint != nil {
			if previous, ok := exec.Checkpoint.Actions[key]; ok {
				if previous.Status == "pending" {
					exec.Checkpoint.BlockedReason = "上一次执行的动作结果未知，请先核对后再继续"
					if exec.PersistCheckpoint != nil {
						_ = exec.PersistCheckpoint(ctx)
					}
					return nil, errors.New(exec.Checkpoint.BlockedReason)
				}
				if previous.Status == "completed" {
					if exec.Progress != nil {
						exec.Progress("end", action, previous.Result, nil)
					}
					results = append(results, previous.Result)
					continue
				}
			}
			exec.Checkpoint.Actions[key] = canvasAgentCheckpointAction{Name: action.Name, Arguments: action.Arguments, Step: step, Sequence: sequence, Status: "pending"}
			if exec.PersistCheckpoint != nil {
				if err := exec.PersistCheckpoint(ctx); err != nil {
					return nil, err
				}
			}
		}
		if exec.Progress != nil {
			exec.Progress("start", action, nil, nil)
		}
		result, err := executeCanvasAgentAction(ctx, exec, action)
		if exec.Progress != nil {
			exec.Progress("end", action, result, err)
		}
		if err != nil {
			if exec.Checkpoint != nil {
				exec.Checkpoint.BlockedReason = "动作结果未知，请先核对后再继续"
				if exec.PersistCheckpoint != nil {
					_ = exec.PersistCheckpoint(ctx)
				}
			}
			return nil, err
		}
		if exec.Checkpoint != nil {
			entry := exec.Checkpoint.Actions[key]
			entry.Result, entry.Status = result, "completed"
			exec.Checkpoint.Actions[key] = entry
			if exec.PersistCheckpoint != nil {
				if err := exec.PersistCheckpoint(ctx); err != nil {
					return nil, err
				}
			}
		}
		results = append(results, result)
	}
	if exec.Checkpoint != nil && len(normalized) > 0 {
		exec.Checkpoint.LastCompletedStep = step
		exec.Checkpoint.PendingDecision = ""
		if exec.PersistCheckpoint != nil {
			if err := exec.PersistCheckpoint(ctx); err != nil {
				return nil, err
			}
		}
	}
	return results, nil
}

// All progress callbacks run outside Mu, including approval and error paths.
func executeCanvasAgentAction(ctx context.Context, exec *AgentExecution, action AgentAction) (AgentToolResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if action.Name == "read_result" {
		if exec.ReadResult == nil {
			return nil, errors.New("read_result: execution result reader is unavailable")
		}
		offset := 0
		if value, exists := action.Arguments["offset"]; exists {
			offset, _ = canvasAgentResultOffset(value)
		}
		return exec.ReadResult(ctx, stringArg(action.Arguments, "artifactId"), offset)
	}
	if action.Name == "get_generation_task" || action.Name == "get_media_task_status" {
		exec.Mu.Lock()
		target := findCanvasNode(exec.Project, stringArg(action.Arguments, "nodeId"))
		if target != nil {
			target = map[string]any{"id": itemString(target, "id")}
		}
		exec.Mu.Unlock()
		if target == nil {
			return AgentToolResult{"ok": false, "code": "node_not_found", "message": "找不到节点 " + stringArg(action.Arguments, "nodeId")}, nil
		}
		result, err := ReadAgentMediaTask(ctx, exec, target)
		return enrichCanvasAgentMediaResult(exec, result), err
	}
	if isCanvasAgentMediaAction(action.Name) {
		result, err := executeCanvasAgentMedia(ctx, exec, action)
		result = enrichCanvasAgentMediaResult(exec, result)
		attachCanvasAgentMediaPlan(exec, action, result)
		return result, err
	}
	if action.Name == "delete_node" && exec.Approve != nil {
		if exec.Progress != nil {
			exec.Progress("waiting", action, nil, nil)
		}
		if err := exec.Approve(ctx, action); err != nil {
			result := AgentToolResult{"ok": false, "code": "approval_required", "message": err.Error()}
			if ctx.Err() != nil {
				return result, ctx.Err()
			}
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return result, err
			}
			return result, nil
		}
	}
	exec.Mu.Lock()
	defer exec.Mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if action.Name == "update_plan" {
		return executeCanvasAgentPlan(exec, action)
	}
	beforeProject, beforeState := cloneAgentMap(exec.Project), cloneAgentMap(exec.State)
	beforeSelection := append([]string(nil), exec.SelectedNodeIDs...)
	if action.Name != "create_primary_script_node" && isCanvasWriteAction(action.Name) && boolValue(exec.Project["autoTitlePending"]) {
		exec.Project["autoTitlePending"] = false
	}
	result, changed, err := executeCanvasAgentStructural(ctx, exec, action)
	if err == nil && changed {
		err = persistCanvasAgent(ctx, exec)
	}
	if err != nil {
		exec.Project, exec.State, exec.SelectedNodeIDs = beforeProject, beforeState, beforeSelection
		return nil, err
	}
	return result, err
}

func normalizeCanvasAgentActions(actions []AgentAction) ([]AgentAction, error) {
	if len(actions) > maxCanvasAgentActions {
		return nil, fmt.Errorf("too_many_actions: 单批最多 %d 个画布动作，当前 %d 个，整批已拒绝", maxCanvasAgentActions, len(actions))
	}
	out := make([]AgentAction, len(actions))
	for i, action := range actions {
		if _, ok := canvasAgentActionFields[action.Name]; !ok {
			return nil, fmt.Errorf("unknown_tool: 模型返回了不允许的工具 %q", action.Name)
		}
		args := action.Arguments
		if args == nil {
			args = map[string]any{}
		}
		for key := range args {
			if !canvasAgentActionFields[action.Name][key] {
				return nil, fmt.Errorf("unknown_field: 工具 %s 包含未定义字段：%s", action.Name, key)
			}
		}
		out[i] = action
		out[i].Arguments = args
		required := map[string]bool{}
		switch action.Name {
		case "get_node", "get_upstream_nodes", "get_downstream_nodes", "get_connected_nodes", "get_generation_task", "get_media_task_status", "delete_node":
			required["nodeId"] = true
		case "read_skill":
			required["skillId"] = true
		case "read_skill_file":
			required["skillId"], required["path"] = true, true
		case "read_result":
			required["artifactId"] = true
		case "set_agent_state":
			required["phase"] = true
		case "update_plan":
			required["plan"] = true
		case "create_primary_script_node":
			required["title"], required["content"], required["projectTitle"] = true, true, true
		case "create_text_node":
			required["title"], required["content"] = true, true
		case "update_text_node":
			required["nodeId"] = true
		case "update_node":
			required["nodeId"], required["title"] = true, true
		case "create_connection":
			required["fromNodeId"], required["toNodeId"] = true, true
		case "delete_connection":
			required["connectionId"] = true
		case "create_group":
			required["nodeIds"] = true
		case "generate_image", "edit_image", "generate_video", "generate_audio":
			required["prompt"], required["sourceNodeIds"] = true, true
		}
		for key := range required {
			if _, ok := args[key]; !ok {
				return nil, fmt.Errorf("invalid_args: %s 必须提供 %s", action.Name, key)
			}
		}
		if action.Name == "update_plan" {
			plan, err := normalizeCanvasAgentPlan(args["plan"])
			if err != nil {
				return nil, err
			}
			if explanation, exists := args["explanation"]; exists {
				text, ok := explanation.(string)
				if !ok || len([]rune(text)) > maxCanvasAgentPlanExplanation {
					return nil, errors.New("invalid_args: explanation 必须是至多 2000 字的字符串")
				}
			}
			// Keep caller-owned maps intact while retaining the validated typed plan.
			normalizedArgs := make(map[string]any, len(args))
			for key, value := range args {
				normalizedArgs[key] = value
			}
			normalizedArgs["plan"] = plan
			out[i].Arguments = normalizedArgs
		}
		for key, value := range args {
			if key == "nodeIds" || key == "sourceNodeIds" || key == "approvedNodeIds" || key == "referenceNodeIds" || key == "seedAudioReferenceNodeIds" {
				if !isStringArray(value) {
					return nil, fmt.Errorf("invalid_args: %s 必须是字符串数组", key)
				}
			}
			if hasCanvasAgentStringField(key) {
				if text, ok := value.(string); !ok || strings.TrimSpace(text) == "" {
					return nil, fmt.Errorf("invalid_args: %s 必须是非空字符串", key)
				}
			}
		}
		if action.Name == "generate_audio" {
			if err := validateAgentAudioArguments(args); err != nil {
				return nil, err
			}
		}
		if phase, ok := args["phase"]; ok {
			text, valid := phase.(string)
			if !valid || !canvasAgentPhases[strings.TrimSpace(text)] {
				return nil, errors.New("invalid_args: 无效的 Agent 创作阶段")
			}
		}
		if value, exists := args["offset"]; exists {
			if _, valid := canvasAgentResultOffset(value); !valid {
				return nil, errors.New("invalid_args: offset 必须是非负整数")
			}
		}
		if value, ok := args["count"]; ok && !validInteger(value, 1, 15) {
			return nil, errors.New("invalid_args: count 必须是 1 到 15 的整数")
		}
		if value, ok := args["seconds"]; ok && !validInteger(value, -1, 30) {
			return nil, errors.New("invalid_args: seconds 必须是 -1 到 30 的整数")
		}
		if value, ok := args["targetDurationSeconds"]; ok {
			if !validPositiveNumber(value) {
				return nil, errors.New("invalid_args: targetDurationSeconds 必须是正数")
			}
		}
		if value, ok := args["generateAudio"]; ok {
			if _, valid := value.(bool); !valid {
				return nil, errors.New("invalid_args: generateAudio 必须是布尔值")
			}
		}
		if action.Name == "update_text_node" && args["title"] == nil && args["content"] == nil {
			return nil, errors.New("invalid_args: update_text_node 缺少 title 或 content")
		}
		if action.Name == "create_group" && len(stringArgs(args, "nodeIds")) < 2 {
			return nil, errors.New("invalid_args: create_group 至少需要两个节点")
		}
		if action.Name == "edit_image" && len(stringArgs(args, "sourceNodeIds")) == 0 {
			return nil, errors.New("invalid_args: edit_image 缺少图片来源节点")
		}
	}
	return out, nil
}

func validateAgentAudioArguments(args map[string]any) error {
	mode := stringArg(args, "referenceMode")
	if _, exists := args["referenceMode"]; exists && mode != "free" && mode != "voice" && mode != "audio" && mode != "image" {
		return errors.New("invalid_args: referenceMode 必须为 free、voice、audio 或 image")
	}
	ids := stringArgs(args, "seedAudioReferenceNodeIds")
	if raw, exists := args["seedAudioReferenceNodeIds"]; exists {
		count := 0
		switch values := raw.(type) {
		case []string:
			count = len(values)
		case []any:
			count = len(values)
		}
		if len(ids) != count || count > 3 {
			return errors.New("invalid_args: Seed-Audio 参考节点最多 3 个，ID 不可为空或重复")
		}
	}
	if stringArg(args, "voice") != "" && (mode != "" && mode != "voice" || len(ids) > 0) {
		return errors.New("invalid_args: Seed-Audio voice 不能与图片或音频参考混用")
	}
	if len(ids) > 0 && (mode == "free" || mode == "voice") || mode == "image" && len(ids) != 1 || mode == "audio" && (len(ids) < 1 || len(ids) > 3) {
		return errors.New("invalid_args: 音频参考需要 1–3 个有序节点，图片参考需要 1 个节点，free／voice 不接收媒体参考")
	}
	attached := map[string]bool{}
	for _, id := range stringArgs(args, "sourceNodeIds") {
		attached[id] = true
	}
	for _, id := range ids {
		if !attached[id] {
			return fmt.Errorf("invalid_args: 参考节点 %s 必须包含在 sourceNodeIds 中", id)
		}
	}
	return nil
}

func isCanvasAgentMediaAction(name string) bool {
	return name == "generate_image" || name == "edit_image" || name == "generate_video" || name == "generate_audio"
}

func hasCanvasAgentStringField(key string) bool {
	switch key {
	case "nodeId", "fromNodeId", "toNodeId", "connectionId", "skillId", "path", "artifactId", "title", "content", "projectTitle", "prompt", "size", "voice", "instructions", "referenceMode", "brief", "approvedPlan", "planItemId":
		return true
	default:
		return false
	}
}
func validInteger(value any, min, max int) bool {
	number := canvasLayoutNumber(value)
	switch value.(type) {
	case float64, int, int64:
	default:
		return false
	}
	return math.Trunc(number) == number && number >= float64(min) && number <= float64(max)
}
func validPositiveNumber(value any) bool {
	number := canvasLayoutNumber(value)
	switch value.(type) {
	case float64, int, int64:
	default:
		return false
	}
	return number > 0 && !math.IsNaN(number) && !math.IsInf(number, 0)
}
func isStringArray(value any) bool {
	switch values := value.(type) {
	case []any:
		if len(values) > 50 {
			return false
		}
		for _, item := range values {
			if text, ok := item.(string); !ok || strings.TrimSpace(text) == "" {
				return false
			}
		}
		return true
	case []string:
		return len(values) <= 50
	}
	return false
}
func stringArg(args map[string]any, key string) string {
	text, _ := args[key].(string)
	return strings.TrimSpace(text)
}
func stringArgs(args map[string]any, key string) []string {
	value := args[key]
	var raw []any
	if values, ok := value.([]any); ok {
		raw = values
	} else if values, ok := value.([]string); ok {
		for _, item := range values {
			raw = append(raw, item)
		}
	}
	seen := map[string]bool{}
	result := []string{}
	for _, value := range raw {
		if text, ok := value.(string); ok && strings.TrimSpace(text) != "" && !seen[strings.TrimSpace(text)] {
			text = strings.TrimSpace(text)
			seen[text] = true
			result = append(result, text)
		}
	}
	return result
}

func persistCanvasAgent(ctx context.Context, exec *AgentExecution) error {
	if exec.Persist == nil {
		return nil
	}
	if err := exec.Persist(ctx, exec.Project, exec.State); err != nil {
		return err
	}
	if exec.Emit != nil {
		exec.Emit("canvas", map[string]any{"project": exec.Project, "state": exec.State})
	}
	return nil
}

func executeCanvasAgentStructural(ctx context.Context, exec *AgentExecution, action AgentAction) (AgentToolResult, bool, error) {
	args := action.Arguments
	nodes := canvasNodes(exec.Project)
	connections := canvasConnections(exec.Project)
	node := func(id string) map[string]any {
		for _, item := range nodes {
			if item["id"] == id {
				return item
			}
		}
		return nil
	}
	missing := func(id string) AgentToolResult {
		return AgentToolResult{"ok": false, "code": "node_not_found", "message": "找不到节点 " + id}
	}
	switch action.Name {
	case "get_canvas_summary":
		summaries := make([]any, 0, min(len(nodes), 120))
		for _, item := range nodes[:min(len(nodes), 120)] {
			summaries = append(summaries, canvasNodeSummary(item))
		}
		return AgentToolResult{"ok": true, "project": map[string]any{"id": exec.Project["id"], "title": exec.Project["title"]}, "selectedNodeIds": exec.SelectedNodeIDs, "nodes": summaries, "connections": connections[:min(len(connections), 240)]}, false, nil
	case "get_selected_nodes":
		selected := map[string]bool{}
		for _, id := range exec.SelectedNodeIDs {
			selected[id] = true
		}
		result := []any{}
		for _, item := range nodes {
			if selected[itemString(item, "id")] {
				result = append(result, canvasNodeSummary(item))
			}
		}
		return AgentToolResult{"ok": true, "nodes": result}, false, nil
	case "get_generation_config":
		return AgentToolResult{"ok": true, "config": safeAgentConfig(exec.Config)}, false, nil
	case "get_node":
		id := stringArg(args, "nodeId")
		if item := node(id); item != nil {
			return AgentToolResult{"ok": true, "node": canvasNodeSummary(item)}, false, nil
		}
		return missing(id), false, nil
	case "get_upstream_nodes", "get_downstream_nodes", "get_connected_nodes":
		id := stringArg(args, "nodeId")
		if node(id) == nil {
			return missing(id), false, nil
		}
		upstreamIDs, downstreamIDs := []string{}, []string{}
		for _, edge := range connections {
			if edge["toNodeId"] == id {
				upstreamIDs = append(upstreamIDs, itemString(edge, "fromNodeId"))
			}
			if edge["fromNodeId"] == id {
				downstreamIDs = append(downstreamIDs, itemString(edge, "toNodeId"))
			}
		}
		upstream, downstream := summarizeIDs(nodes, upstreamIDs), summarizeIDs(nodes, downstreamIDs)
		if action.Name == "get_upstream_nodes" {
			return AgentToolResult{"ok": true, "nodes": upstream}, false, nil
		}
		if action.Name == "get_downstream_nodes" {
			return AgentToolResult{"ok": true, "nodes": downstream}, false, nil
		}
		return AgentToolResult{"ok": true, "upstream": upstream, "downstream": downstream}, false, nil
	case "read_skill":
		id := stringArg(args, "skillId")
		skill, ok := exec.Skills[id]
		if !ok {
			return AgentToolResult{"ok": false, "code": "skill_not_selected", "message": "Skill 未选择"}, false, nil
		}
		return AgentToolResult{"ok": true, "skill": skill}, false, nil
	case "read_skill_file":
		id, path := stringArg(args, "skillId"), stringArg(args, "path")
		skill, ok := exec.Skills[id]
		if !ok {
			return AgentToolResult{"ok": false, "code": "skill_not_selected", "message": "Skill 未选择"}, false, nil
		}
		for _, file := range skill.Files {
			if file.Path == path && file.Kind == "file" {
				return AgentToolResult{"ok": true, "skillId": id, "path": path, "content": file.Content}, false, nil
			}
		}
		return AgentToolResult{"ok": false, "code": "skill_file_not_found", "message": "Skill 文件不存在"}, false, nil
	case "set_agent_state":
		referenced := append(stringArgs(args, "approvedNodeIds"), stringArgs(args, "referenceNodeIds")...)
		for _, id := range referenced {
			if node(id) == nil {
				return missing(id), false, nil
			}
		}
		if exec.State == nil {
			exec.State = map[string]any{}
		}
		nextPhase := stringArg(args, "phase")
		if current, ok := exec.State["phase"].(string); ok && agentPhaseIndex(nextPhase) < agentPhaseIndex(current) {
			return AgentToolResult{"ok": false, "code": "invalid_phase", "message": "创作阶段不能回退"}, false, nil
		}
		for key, value := range args {
			exec.State[key] = value
		}
		return AgentToolResult{"ok": true, "state": exec.State}, true, nil
	case "create_primary_script_node", "create_text_node":
		sources := stringArgs(args, "sourceNodeIds")
		for _, id := range sources {
			if node(id) == nil {
				return missing(id), false, nil
			}
		}
		title, content := stringArg(args, "title"), stringArg(args, "content")
		nodeID := newID("node")
		width, height := 320, 220
		if action.Name == "create_primary_script_node" {
			width, height = 550, 600
		}
		created := map[string]any{"id": nodeID, "type": "text", "title": title, "position": nextAgentPosition(nodes, sources, width, height), "width": width, "height": height, "metadata": map[string]any{"content": content, "prompt": content, "status": "success"}}
		nodes = append(nodes, created)
		setCanvasNodes(exec.Project, nodes)
		edgeIDs := []string{}
		for _, source := range sources {
			edge := map[string]any{"id": newID("connection"), "fromNodeId": source, "toNodeId": nodeID}
			connections = append(connections, edge)
			edgeIDs = append(edgeIDs, edge["id"].(string))
		}
		setCanvasConnections(exec.Project, connections)
		if action.Name == "create_primary_script_node" && boolValue(exec.Project["autoTitlePending"]) {
			exec.Project["title"] = stringArg(args, "projectTitle")
			exec.Project["autoTitlePending"] = false
		}
		exec.SelectedNodeIDs = []string{nodeID}
		return AgentToolResult{"ok": true, "nodeId": nodeID, "connectionIds": edgeIDs, "node": canvasNodeSummary(created)}, true, nil
	case "update_text_node":
		id := stringArg(args, "nodeId")
		target := node(id)
		if target == nil {
			return missing(id), false, nil
		}
		if target["type"] != "text" {
			return AgentToolResult{"ok": false, "code": "invalid_node_type", "message": "只能用 update_text_node 修改文本节点"}, false, nil
		}
		metadata := nodeMetadata(target)
		if value := stringArg(args, "title"); value != "" {
			target["title"] = value
		}
		if value := stringArg(args, "content"); value != "" {
			metadata["content"], metadata["prompt"], metadata["status"] = value, value, "success"
		}
		target["metadata"] = metadata
		return AgentToolResult{"ok": true, "nodeId": id, "node": canvasNodeSummary(target)}, true, nil
	case "update_node":
		id := stringArg(args, "nodeId")
		target := node(id)
		if target == nil {
			return missing(id), false, nil
		}
		target["title"] = stringArg(args, "title")
		return AgentToolResult{"ok": true, "nodeId": id, "node": canvasNodeSummary(target)}, true, nil
	case "delete_node":
		id := stringArg(args, "nodeId")
		if node(id) == nil {
			return missing(id), false, nil
		}
		deleted := canvasDeletionIDs(nodes, id)
		deletedIDs := []string{}
		for _, item := range nodes {
			if deleted[itemString(item, "id")] {
				deletedIDs = append(deletedIDs, itemString(item, "id"))
			}
		}
		edges := []map[string]any{}
		for _, edge := range connections {
			if !deleted[itemString(edge, "fromNodeId")] && !deleted[itemString(edge, "toNodeId")] {
				edges = append(edges, edge)
			}
		}
		setCanvasNodes(exec.Project, updateAfterCanvasDeletion(nodes, deleted))
		setCanvasConnections(exec.Project, edges)
		if exec.User.ID != "" && !exec.Local {
			if err := DeleteUserCanvasTasks(exec.User.ID, projectID(exec.Project), deletedIDs); err != nil {
				return nil, false, err
			}
		}
		return AgentToolResult{"ok": true, "deletedNodeIds": deletedIDs}, true, nil
	case "create_connection":
		from, to := stringArg(args, "fromNodeId"), stringArg(args, "toNodeId")
		source, target := node(from), node(to)
		if source == nil {
			return missing(from), false, nil
		}
		if target == nil {
			return missing(to), false, nil
		}
		if from == to {
			return AgentToolResult{"ok": false, "code": "self_connection", "message": "节点不能连接到自身"}, false, nil
		}
		for _, edge := range connections {
			if edge["fromNodeId"] == from && edge["toNodeId"] == to {
				return AgentToolResult{"ok": false, "code": "duplicate_connection", "message": "连线已经存在"}, false, nil
			}
		}
		if wouldCanvasCycle(connections, from, to) {
			return AgentToolResult{"ok": false, "code": "cycle_connection", "message": "不能创建循环连接"}, false, nil
		}
		if itemString(target, "type") == "videoCompose" && itemString(source, "type") != "video" && itemString(source, "type") != "videoCompose" {
			return AgentToolResult{"ok": false, "code": "invalid_connection", "message": "节点不能连接"}, false, nil
		}
		edge := map[string]any{"id": newID("connection"), "fromNodeId": from, "toNodeId": to}
		setCanvasConnections(exec.Project, append(connections, edge))
		return AgentToolResult{"ok": true, "connectionId": edge["id"]}, true, nil
	case "delete_connection":
		id := stringArg(args, "connectionId")
		kept := []map[string]any{}
		found := false
		for _, edge := range connections {
			if itemString(edge, "id") == id {
				found = true
			} else {
				kept = append(kept, edge)
			}
		}
		if !found {
			return AgentToolResult{"ok": false, "code": "connection_not_found", "message": "找不到连线 " + id}, false, nil
		}
		setCanvasConnections(exec.Project, kept)
		return AgentToolResult{"ok": true, "deletedConnectionId": id}, true, nil
	case "create_group":
		ids := stringArgs(args, "nodeIds")
		selected := []map[string]any{}
		for _, id := range ids {
			target := node(id)
			if target == nil {
				return missing(id), false, nil
			}
			metadata := nodeMetadata(target)
			if metadata["groupId"] != nil || target["type"] == "group" {
				return AgentToolResult{"ok": false, "code": "invalid_group", "message": "分组至少需要两个未分组的普通节点"}, false, nil
			}
			selected = append(selected, target)
		}
		group := createAgentGroup(nodes, selected, stringArg(args, "title"))
		setCanvasNodes(exec.Project, append(nodes, group))
		return AgentToolResult{"ok": true, "groupId": group["id"], "nodeIds": ids}, true, nil
	case "arrange_nodes":
		ids := stringArgs(args, "nodeIds")
		targets := []map[string]any{}
		if len(ids) == 0 {
			for _, target := range nodes {
				if nodeMetadata(target)["groupId"] == nil && target["type"] != "group" {
					targets = append(targets, target)
				}
			}
		} else {
			for _, id := range ids {
				target := node(id)
				if target == nil {
					return missing(id), false, nil
				}
				targets = append(targets, target)
			}
		}
		arranged := arrangeAgentNodes(nodes, targets)
		return AgentToolResult{"ok": true, "arrangedNodeIds": arranged}, true, nil
	case "get_generation_task", "get_media_task_status":
		id := stringArg(args, "nodeId")
		target := node(id)
		if target == nil {
			return missing(id), false, nil
		}
		nodeType := itemString(target, "type")
		if nodeType != "image" && nodeType != "panorama" && nodeType != "video" && nodeType != "videoCompose" && nodeType != "audio" {
			return AgentToolResult{"ok": false, "code": "not_media_node", "message": "节点 " + id + " 不是媒体节点"}, false, nil
		}
		return AgentToolResult{"ok": true, "type": nodeType, "status": nodeMetadata(target)["status"], "submitted": nodeMetadata(target)["status"] != "idle", "taskId": mediaTaskID(target), "progress": nodeMetadata(target)["progress"], "error": nodeMetadata(target)["errorDetails"]}, false, nil
	}
	return AgentToolResult{"ok": false, "code": "unsupported_tool", "message": "工具不支持"}, false, nil
}

func executeCanvasAgentMedia(ctx context.Context, exec *AgentExecution, action AgentAction) (AgentToolResult, error) {
	args := action.Arguments
	sourceIDs := stringArgs(args, "sourceNodeIds")
	exec.Mu.Lock()
	if err := ctx.Err(); err != nil {
		exec.Mu.Unlock()
		return nil, err
	}
	if planItemID := stringArg(args, "planItemId"); planItemID != "" {
		found := false
		for _, item := range exec.Plan {
			if item.ID == planItemID {
				found = true
				break
			}
		}
		if !found {
			exec.Mu.Unlock()
			return AgentToolResult{"ok": false, "code": "plan_item_not_found", "message": "关联的计划项不存在，媒体任务未提交"}, nil
		}
	}
	beforeProject, beforeState := cloneAgentMap(exec.Project), cloneAgentMap(exec.State)
	beforeSelection := append([]string(nil), exec.SelectedNodeIDs...)
	nodes := canvasNodes(exec.Project)
	sources := make([]map[string]any, 0, len(sourceIDs))
	for _, id := range sourceIDs {
		found := findCanvasNode(exec.Project, id)
		if found == nil {
			exec.Mu.Unlock()
			return AgentToolResult{"ok": false, "code": "node_not_found", "message": "找不到节点 " + id}, nil
		}
		sources = append(sources, found)
	}
	if boolValue(exec.Project["autoTitlePending"]) {
		exec.Project["autoTitlePending"] = false
	}
	mode, nodeType := "image", "image"
	switch action.Name {
	case "generate_video":
		mode, nodeType = "video", "video"
	case "generate_audio":
		mode, nodeType = "audio", "audio"
	}
	if action.Name == "edit_image" {
		valid := false
		for _, source := range sources {
			sourceType := itemString(source, "type")
			if (sourceType == "image" || sourceType == "panorama") && itemString(nodeMetadata(source), "content") != "" {
				valid = true
				break
			}
		}
		if !valid {
			exec.Mu.Unlock()
			return AgentToolResult{"ok": false, "code": "image_reference_required", "message": "图片编辑需要至少一个已有内容的图片节点"}, nil
		}
	}
	prompt, _ := args["prompt"].(string)
	metadata := map[string]any{"prompt": prompt, "excludeUpstreamText": true, "status": "idle", "model": mediaConfigModel(exec.Config, mode), "size": stringArg(args, "size")}
	if metadata["size"] == "" {
		metadata["size"] = configString(exec.Config, mode+"Size")
	}
	if mode == "image" {
		metadata["quality"] = configValue(exec.Config, "quality", "")
		if count, ok := args["count"]; ok {
			metadata["count"] = count
		} else {
			metadata["count"] = 1
		}
	}
	if mode == "video" {
		if seconds, ok := args["seconds"]; ok {
			if message := validateAgentVideoSeconds(mediaConfigModel(exec.Config, mode), canvasLayoutNumber(seconds)); message != "" {
				exec.Mu.Unlock()
				return AgentToolResult{"ok": false, "code": "unsupported_duration", "message": message}, nil
			}
			metadata["seconds"] = fmt.Sprint(seconds)
		} else {
			metadata["seconds"] = configValue(exec.Config, "videoSeconds", "")
		}
		if audio, ok := args["generateAudio"].(bool); ok {
			metadata["generateAudio"] = fmt.Sprint(audio)
		}
	}
	if mode == "audio" {
		if instructions, ok := args["instructions"]; ok {
			metadata["audioInstructions"] = instructions
		}
		if IsSeedAudioModel(agentMediaString(metadata["model"])) {
			seed := agentSeedAudioConfig(exec.Config)
			if referenceMode := stringArg(args, "referenceMode"); referenceMode != "" {
				seed["referenceMode"] = referenceMode
			}
			if voice := stringArg(args, "voice"); voice != "" {
				seed["speaker"], seed["referenceMode"] = voice, "voice"
			}
			if ids := stringArgs(args, "seedAudioReferenceNodeIds"); len(ids) > 0 && seed["referenceMode"] != "audio" && seed["referenceMode"] != "image" {
				exec.Mu.Unlock()
				return AgentToolResult{"ok": false, "code": "invalid_audio_reference", "message": "显式媒体参考需要 audio 或 image 参考方式，不能与 free／voice 混用"}, nil
			}
			metadata["seedAudio"] = seed
			metadata["seedAudioReferenceNodeIds"] = stringArgs(args, "seedAudioReferenceNodeIds")
			config := agentMediaEffectiveConfig(exec.Config, metadata, mode)
			if _, err := agentSeedAudioSources(config, metadata, sources); err != nil {
				exec.Mu.Unlock()
				return AgentToolResult{"ok": false, "code": "invalid_audio_reference", "message": err.Error()}, nil
			}
			if len([]rune(BuildSeedAudioPrompt(prompt, agentMediaString(config["audioInstructions"])))) > 3000 {
				exec.Mu.Unlock()
				return AgentToolResult{"ok": false, "code": "invalid_audio_prompt", "message": "Seed-Audio 提示词与声音说明合计不能超过 3000 个字符"}, nil
			}
		} else {
			if args["referenceMode"] != nil || args["seedAudioReferenceNodeIds"] != nil {
				exec.Mu.Unlock()
				return AgentToolResult{"ok": false, "code": "unsupported_audio_reference", "message": "referenceMode 和 seedAudioReferenceNodeIds 仅供 Seed-Audio 使用"}, nil
			}
			if voice := stringArg(args, "voice"); voice != "" {
				metadata["audioVoice"] = voice
			}
		}
	}
	nodeID, title := newID("node"), stringArg(args, "title")
	if title == "" {
		title = prompt
		if len([]rune(title)) > 32 {
			title = string([]rune(title)[:32])
		}
	}
	created := map[string]any{"id": nodeID, "type": nodeType, "title": title, "position": nextAgentPosition(nodes, sourceIDs, 360, 260), "width": 360, "height": 260, "metadata": metadata}
	nodes = append(nodes, created)
	edges := canvasConnections(exec.Project)
	edgeIDs := []string{}
	for _, sourceID := range sourceIDs {
		edge := map[string]any{"id": newID("connection"), "fromNodeId": sourceID, "toNodeId": nodeID}
		edges = append(edges, edge)
		edgeIDs = append(edgeIDs, edge["id"].(string))
	}
	setCanvasNodes(exec.Project, nodes)
	setCanvasConnections(exec.Project, edges)
	exec.SelectedNodeIDs = []string{nodeID}
	if err := persistCanvasAgent(ctx, exec); err != nil {
		exec.Project, exec.State, exec.SelectedNodeIDs = beforeProject, beforeState, beforeSelection
		exec.Mu.Unlock()
		return nil, err
	}
	autoSubmit := boolValue(exec.Config["autoSubmitMedia"])
	exec.Mu.Unlock()
	if !autoSubmit {
		return AgentToolResult{"ok": true, "submitted": false, "status": "idle", "nodeId": nodeID, "createdNodeIds": []string{nodeID}, "connectionIds": edgeIDs, "message": "媒体节点已创建，自动提交已关闭，请确认后手动提交生成"}, nil
	}
	result, err := SubmitAgentMedia(ctx, exec, action, created, sources)
	if err != nil {
		// The node is already persisted even if task submission fails.
		return AgentToolResult{"ok": false, "nodeId": nodeID, "createdNodeIds": []string{nodeID}, "connectionIds": edgeIDs}, err
	}
	if result == nil {
		result = AgentToolResult{}
	}
	if _, exists := result["nodeId"]; !exists {
		result["nodeId"] = nodeID
	}
	if _, exists := result["createdNodeIds"]; !exists {
		result["createdNodeIds"] = []string{nodeID}
	}
	result["connectionIds"] = edgeIDs
	return result, nil
}

func cloneAgentMap(value map[string]any) map[string]any {
	if value == nil {
		return nil
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return nil
	}
	var clone map[string]any
	if json.Unmarshal(raw, &clone) != nil {
		return nil
	}
	return clone
}
func canvasNodes(project map[string]any) []map[string]any {
	raw := project["nodes"]
	result := []map[string]any{}
	switch values := raw.(type) {
	case []any:
		for _, item := range values {
			if value, ok := item.(map[string]any); ok {
				result = append(result, value)
			}
		}
	case []map[string]any:
		result = append(result, values...)
	}
	return result
}
func canvasConnections(project map[string]any) []map[string]any {
	raw := project["connections"]
	result := []map[string]any{}
	switch values := raw.(type) {
	case []any:
		for _, item := range values {
			if value, ok := item.(map[string]any); ok {
				result = append(result, value)
			}
		}
	case []map[string]any:
		result = append(result, values...)
	}
	return result
}
func setCanvasNodes(project map[string]any, nodes []map[string]any) {
	values := make([]any, len(nodes))
	for i, item := range nodes {
		values[i] = item
	}
	project["nodes"] = values
}
func setCanvasConnections(project map[string]any, edges []map[string]any) {
	values := make([]any, len(edges))
	for i, item := range edges {
		values[i] = item
	}
	project["connections"] = values
}
func nodeMetadata(node map[string]any) map[string]any {
	value, ok := node["metadata"].(map[string]any)
	if !ok {
		value = map[string]any{}
		node["metadata"] = value
	}
	return value
}
func itemString(item map[string]any, key string) string { value, _ := item[key].(string); return value }
func boolValue(value any) bool {
	switch result := value.(type) {
	case bool:
		return result
	case string:
		return strings.EqualFold(strings.TrimSpace(result), "true")
	}
	return false
}
func projectID(project map[string]any) string { return itemString(project, "id") }
func configString(config map[string]any, key string) string {
	value, _ := config[key].(string)
	return strings.TrimSpace(value)
}
func configValue(config map[string]any, key, fallback string) any {
	if value, ok := config[key]; ok {
		return value
	}
	return fallback
}
func mediaConfigModel(config map[string]any, mode string) string {
	keys := map[string]string{"image": "imageModel", "video": "videoModel", "audio": "audioModel"}
	if value := configString(config, keys[mode]); value != "" {
		return value
	}
	return configString(config, "model")
}
func mediaTaskID(node map[string]any) string {
	metadata := nodeMetadata(node)
	for _, key := range []string{"imageTaskId", "videoTaskId", "audioTaskId", "imageTaskResultId", "videoTaskVideoId", "audioTaskResultId"} {
		if value := itemString(metadata, key); value != "" {
			return value
		}
	}
	return ""
}
func canvasNodeSummary(node map[string]any) map[string]any {
	metadata := nodeMetadata(node)
	result := map[string]any{"id": itemString(node, "id"), "type": itemString(node, "type"), "title": itemString(node, "title"), "status": configValue(metadata, "status", "idle"), "model": metadata["model"], "size": metadata["size"], "seconds": metadata["seconds"], "generateAudio": metadata["generateAudio"], "taskId": mediaTaskID(node), "progress": metadata["progress"], "error": metadata["errorDetails"], "groupId": metadata["groupId"]}
	content := itemString(metadata, "content")
	if itemString(node, "type") == "text" {
		if len([]rune(content)) > 4000 {
			content = string([]rune(content)[:4000])
		}
		result["text"] = content
	} else if content != "" && !strings.HasPrefix(content, "data:") {
		result["mediaUrl"] = content
		result["hasMedia"] = true
	}
	prompt := itemString(metadata, "prompt")
	if prompt != "" {
		if len([]rune(prompt)) > 4000 {
			prompt = string([]rune(prompt)[:4000])
		}
		result["prompt"] = prompt
	}
	return result
}
func summarizeIDs(nodes []map[string]any, ids []string) []any {
	result := []any{}
	for _, id := range ids {
		for _, node := range nodes {
			if itemString(node, "id") == id {
				result = append(result, canvasNodeSummary(node))
				break
			}
		}
	}
	return result
}
func safeAgentConfig(config map[string]any) map[string]any {
	allowed := map[string]bool{"model": true, "textModel": true, "imageModel": true, "videoModel": true, "audioModel": true, "quality": true, "vquality": true, "size": true, "videoSize": true, "videoSeconds": true, "videoGenerateAudio": true, "autoSubmitMedia": true, "audioVoice": true, "audioFormat": true, "audioSpeed": true, "audioInstructions": true, "videoSupportsAudio": true}
	result := map[string]any{}
	for key, value := range config {
		if allowed[key] {
			result[key] = value
		}
	}
	if IsSeedAudioModel(mediaConfigModel(config, "audio")) {
		result["seedAudio"] = agentSeedAudioConfig(config)
		result["audioCapabilities"] = map[string]any{
			"mode": "scene", "referenceModes": []string{"free", "voice", "audio", "image"},
			"maxPromptCharacters": 3000, "maxDurationSeconds": 120, "durationControl": "prompt",
			"maxAudioReferences": 3, "maxAudioReferenceDurationSeconds": 30, "maxImageReferences": 1, "maxReferenceBytes": 10 << 20,
			"referencesRequireExplicitSelection": true, "referenceOrder": "seedAudioReferenceNodeIds defines @音频1, @音频2, @音频3",
			"referenceMutualExclusion": "free: no references; voice: one speaker ID; audio: 1–3 audio nodes; image: one image node; no mixed modes",
			"formats":                  []string{"mp3", "wav", "pcm", "ogg_opus"},
			"sampleRates":              map[string]any{"mp3": []int{8000, 16000, 24000, 32000, 44100, 48000}, "wav": []int{8000, 16000, 24000, 32000, 40000, 44100, 48000}, "pcm": []int{8000, 16000, 24000, 32000, 40000, 44100, 48000}, "ogg_opus": []int{48000}},
			"sampleRateAuto":           0, "speechRateRange": []int{-50, 100}, "loudnessRateRange": []int{-50, 100}, "pitchRateRange": []int{-12, 12},
			"instructions": "appended as 声音与演绎说明; approved dialogue stays verbatim in quoted scene text", "independentAudio": true, "videoMuxing": false,
		}
	} else {
		result["audioCapabilities"] = map[string]any{"mode": "tts", "prompt": "exact spoken text", "instructions": "voice and performance only", "independentAudio": true, "videoMuxing": false}
	}
	return result
}
func findCanvasNode(project map[string]any, id string) map[string]any {
	for _, node := range canvasNodes(project) {
		if itemString(node, "id") == id {
			return node
		}
	}
	return nil
}
func wouldCanvasCycle(edges []map[string]any, from, to string) bool {
	downstream := map[string][]string{}
	for _, edge := range edges {
		downstream[itemString(edge, "fromNodeId")] = append(downstream[itemString(edge, "fromNodeId")], itemString(edge, "toNodeId"))
	}
	pending := []string{to}
	visited := map[string]bool{}
	for len(pending) > 0 {
		id := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if id == from {
			return true
		}
		if visited[id] {
			continue
		}
		visited[id] = true
		pending = append(pending, downstream[id]...)
	}
	return false
}

func BuildAgentSkillPrompt(ctx context.Context, exec *AgentExecution, skillIDs []string) (string, error) {
	if exec == nil {
		return "", errors.New("agent execution is required")
	}
	selected := map[string]model.AgentSkill{}
	system, err := ListSystemAgentSkills(ctx)
	if err != nil {
		return "", err
	}
	user, err := ListUserAgentSkills(ctx, exec.User.ID)
	if err != nil {
		return "", err
	}
	available := append(system, user...)
	wanted := map[string]bool{}
	for _, id := range skillIDs {
		wanted[strings.TrimSpace(id)] = true
	}
	for _, skill := range available {
		if wanted[skill.ID] && skill.Enabled {
			files, fileErr := repository.ListAgentSkillFiles(ctx, skill.ID)
			if fileErr != nil {
				return "", fileErr
			}
			skill.Files = files
			selected[skill.ID] = skill
		}
	}
	if len(selected) != len(wanted) {
		return "", errors.New("selected Skill unavailable")
	}
	exec.Skills = selected
	parts := []string{coreAgentSkill, workflowAgentSkill}
	if len(selected) > 0 {
		parts = []string{coreAgentSkill, "用户已主动启用 Skill。遵循这些 Skill 的规则，不叠加默认 Workflow。", "已选择 Skill："}
		for _, id := range skillIDs {
			if skill, ok := selected[strings.TrimSpace(id)]; ok {
				parts = append(parts, skill.Content)
			}
		}
	}
	return strings.Join(parts, "\n\n"), nil
}
