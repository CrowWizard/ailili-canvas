package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/CrowWizard/canvas/model"
)

const (
	maxCanvasAgentPlanItems       = 50
	maxCanvasAgentPlanExplanation = 2000
)

var canvasAgentPlanStatuses = []string{"pending", "running", "waiting", "completed", "failed", "cancelled"}

func canvasAgentPlanSchema() map[string]any {
	ref := map[string]any{"type": "array", "maxItems": 50, "items": map[string]any{"type": "string", "minLength": 1}}
	return map[string]any{
		"type": "array", "maxItems": maxCanvasAgentPlanItems,
		"items": map[string]any{
			"type": "object", "required": []string{"id", "title", "status"}, "additionalProperties": false,
			"properties": map[string]any{
				"id":      map[string]any{"type": "string", "minLength": 1, "maxLength": 100},
				"title":   map[string]any{"type": "string", "minLength": 1, "maxLength": 200},
				"status":  map[string]any{"type": "string", "enum": canvasAgentPlanStatuses},
				"nodeIds": ref, "taskIds": ref,
			},
		},
	}
}

func normalizeCanvasAgentPlan(value any) ([]model.CanvasAgentPlanItem, error) {
	count := 0
	switch items := value.(type) {
	case []any:
		count = len(items)
	case []map[string]any:
		count = len(items)
	case []model.CanvasAgentPlanItem:
		count = len(items)
	default:
		return nil, errors.New("invalid_args: plan 必须是计划项数组")
	}
	if count > maxCanvasAgentPlanItems {
		return nil, errors.New("invalid_args: plan 最多包含 50 项")
	}
	plan := make([]model.CanvasAgentPlanItem, count)
	seen := make(map[string]bool, count)
	for index := range count {
		var raw any
		switch items := value.(type) {
		case []any:
			raw = items[index]
		case []map[string]any:
			raw = items[index]
		case []model.CanvasAgentPlanItem:
			raw = items[index]
		}
		item, err := normalizeCanvasAgentPlanItem(raw)
		if err != nil {
			return nil, fmt.Errorf("invalid_args: plan 第 %d 项：%s", index+1, err)
		}
		if seen[item.ID] {
			return nil, errors.New("invalid_args: plan 的 id 必须唯一")
		}
		seen[item.ID] = true
		plan[index] = item
	}
	return plan, nil
}

func normalizeCanvasAgentPlanItem(value any) (model.CanvasAgentPlanItem, error) {
	item := model.CanvasAgentPlanItem{}
	switch raw := value.(type) {
	case model.CanvasAgentPlanItem:
		item = raw
		if !validCanvasAgentPlanRefs(item.NodeIDs) || !validCanvasAgentPlanRefs(item.TaskIDs) {
			return item, errors.New("节点和任务引用必须是至多 50 项的非空字符串数组")
		}
		item.NodeIDs = canvasAgentPlanRefs(item.NodeIDs)
		item.TaskIDs = canvasAgentPlanRefs(item.TaskIDs)
	case map[string]any:
		for key, value := range raw {
			switch key {
			case "id", "title", "status":
				text, ok := value.(string)
				if !ok {
					return item, fmt.Errorf("%s 必须是字符串", key)
				}
				switch key {
				case "id":
					item.ID = text
				case "title":
					item.Title = text
				case "status":
					item.Status = text
				}
			case "nodeIds", "taskIds":
				if !validCanvasAgentPlanRefs(value) {
					return item, fmt.Errorf("%s 必须是至多 50 项的非空字符串数组", key)
				}
				if key == "nodeIds" {
					item.NodeIDs = canvasAgentPlanRefs(value)
				} else {
					item.TaskIDs = canvasAgentPlanRefs(value)
				}
			default:
				return item, fmt.Errorf("包含未定义字段 %s", key)
			}
		}
	default:
		return item, errors.New("必须是计划项对象")
	}
	item.ID, item.Title = strings.TrimSpace(item.ID), strings.TrimSpace(item.Title)
	if item.ID == "" || utf8.RuneCountInString(item.ID) > 100 {
		return item, errors.New("id 必须是至多 100 字的非空稳定标识")
	}
	if item.Title == "" || utf8.RuneCountInString(item.Title) > 200 {
		return item, errors.New("title 必须是至多 200 字的非空标题")
	}
	validStatus := false
	for _, status := range canvasAgentPlanStatuses {
		if item.Status == status {
			validStatus = true
			break
		}
	}
	if !validStatus {
		return item, errors.New("status 无效")
	}
	return item, nil
}

func validCanvasAgentPlanRefs(value any) bool {
	switch refs := value.(type) {
	case []string:
		if len(refs) > 50 {
			return false
		}
		for _, ref := range refs {
			if strings.TrimSpace(ref) == "" {
				return false
			}
		}
		return true
	case []any:
		return isStringArray(refs)
	default:
		return false
	}
}

func canvasAgentPlanRefs(value any) []string {
	var refs []string
	switch values := value.(type) {
	case []string:
		for _, value := range values {
			refs = appendCanvasAgentProgressIDs(refs, value)
		}
	case []any:
		for _, value := range values {
			text, _ := value.(string)
			refs = appendCanvasAgentProgressIDs(refs, text)
		}
	}
	return refs
}

// Called with exec.Mu held. Plans change only the run projection, never the canvas.
func executeCanvasAgentPlan(exec *AgentExecution, action AgentAction) (AgentToolResult, error) {
	plan := copyCanvasAgentToolPlan(action.Arguments["plan"].([]model.CanvasAgentPlanItem))
	nodes := canvasNodes(exec.Project)
	nodeByID := make(map[string]map[string]any, len(nodes))
	taskCompleted := make(map[string]bool, len(nodes))
	for _, node := range nodes {
		nodeByID[itemString(node, "id")] = node
		metadata, _ := node["metadata"].(map[string]any)
		// A batch root aliases its first child's job, not a separate task.
		if len(stringArgs(metadata, "batchChildIds")) > 0 {
			continue
		}
		for _, key := range []string{"imageTaskId", "videoTaskId", "audioTaskId"} {
			if id := itemString(metadata, key); id != "" {
				status := itemString(metadata, "status")
				taskCompleted[id] = status == "success" || status == "completed"
			}
		}
	}
	for index := range plan {
		item := &plan[index]
		for _, previous := range exec.Plan {
			if previous.ID != item.ID {
				continue
			}
			item.TaskIDs = appendCanvasAgentProgressIDs(item.TaskIDs, previous.TaskIDs...)
			for _, id := range previous.NodeIDs {
				if node := nodeByID[id]; node != nil && isCanvasAgentProgressMediaNode(node) {
					item.NodeIDs = appendCanvasAgentProgressIDs(item.NodeIDs, id)
				}
			}
			break
		}
		for _, id := range item.NodeIDs {
			node := nodeByID[id]
			if node == nil {
				return AgentToolResult{"ok": false, "code": "node_not_found", "message": "计划引用的节点不存在", "nodeId": id}, nil
			}
			if item.Status == "completed" && isCanvasAgentProgressMediaNode(node) {
				metadata, _ := node["metadata"].(map[string]any)
				status := itemString(metadata, "status")
				if status != "success" && status != "completed" {
					return AgentToolResult{"ok": false, "code": "media_not_completed", "message": "关联媒体尚未全部生成成功，不能将计划项标记为已完成"}, nil
				}
			}
		}
		for _, id := range item.TaskIDs {
			completed, exists := taskCompleted[id]
			if !exists {
				return AgentToolResult{"ok": false, "code": "task_not_found", "message": "计划引用的媒体任务不存在", "taskId": id}, nil
			}
			if item.Status == "completed" && !completed {
				return AgentToolResult{"ok": false, "code": "media_not_completed", "message": "关联媒体尚未全部生成成功，不能将计划项标记为已完成"}, nil
			}
		}
	}
	// Independent reference slices prevent callbacks from sharing mutable state.
	exec.Plan = copyCanvasAgentToolPlan(plan)
	return AgentToolResult{"ok": true, "plan": plan, "explanation": stringArg(action.Arguments, "explanation")}, nil
}

func copyCanvasAgentToolPlan(plan []model.CanvasAgentPlanItem) []model.CanvasAgentPlanItem {
	copy := make([]model.CanvasAgentPlanItem, len(plan))
	for index, item := range plan {
		copy[index] = item
		copy[index].NodeIDs = append([]string(nil), item.NodeIDs...)
		copy[index].TaskIDs = append([]string(nil), item.TaskIDs...)
	}
	return copy
}

func isCanvasAgentProgressMediaNode(node map[string]any) bool {
	switch itemString(node, "type") {
	case "image", "panorama", "video", "videoCompose", "audio":
		return true
	default:
		return false
	}
}

// This projection excludes result IDs and batch-root aliases of their first child.
func enrichCanvasAgentMediaResult(exec *AgentExecution, result AgentToolResult) AgentToolResult {
	if result == nil || stringArg(result, "nodeId") == "" {
		return result
	}
	exec.Mu.Lock()
	defer exec.Mu.Unlock()
	root := findCanvasNode(exec.Project, stringArg(result, "nodeId"))
	if root == nil {
		return result
	}
	switch itemString(root, "type") {
	case "image", "panorama", "video", "videoCompose", "audio":
	default:
		return result
	}
	metadata, _ := root["metadata"].(map[string]any)
	ids := stringArgs(metadata, "batchChildIds")
	if len(ids) == 0 {
		ids = []string{itemString(root, "id")}
	}
	media := &model.CanvasAgentMediaProgress{}
	mediaNodeIDs, taskIDs := []string{}, []string{}
	for _, id := range ids {
		node := findCanvasNode(exec.Project, id)
		if node == nil {
			continue
		}
		mediaNodeIDs = append(mediaNodeIDs, id)
		media.Total++
		meta, _ := node["metadata"].(map[string]any)
		switch itemString(meta, "status") {
		case "success", "completed":
			media.Completed++
		case "failed", "error", "cancelled", "interrupted":
			media.Failed++
		default:
			media.Pending++
		}
		for _, key := range []string{"imageTaskId", "videoTaskId", "audioTaskId"} {
			taskIDs = appendCanvasAgentProgressIDs(taskIDs, itemString(meta, key))
		}
	}
	result["mediaNodeIds"], result["taskIds"], result["media"] = mediaNodeIDs, taskIDs, media
	if _, created := result["createdNodeIds"]; created {
		result["createdNodeIds"] = appendCanvasAgentProgressIDs(stringArgs(result, "createdNodeIds"), mediaNodeIDs...)
	}
	return result
}

func attachCanvasAgentMediaPlan(exec *AgentExecution, action AgentAction, result AgentToolResult) {
	planItemID := stringArg(action.Arguments, "planItemId")
	if planItemID == "" || result == nil || len(stringArgs(result, "createdNodeIds")) == 0 {
		return
	}
	exec.Mu.Lock()
	defer exec.Mu.Unlock()
	for index := range exec.Plan {
		item := &exec.Plan[index]
		if item.ID != planItemID {
			continue
		}
		nodeIDs := stringArgs(result, "mediaNodeIds")
		if len(nodeIDs) == 0 {
			nodeIDs = stringArgs(result, "createdNodeIds")
		}
		item.NodeIDs = appendCanvasAgentProgressIDs(append([]string(nil), item.NodeIDs...), nodeIDs...)
		item.TaskIDs = appendCanvasAgentProgressIDs(append([]string(nil), item.TaskIDs...), stringArgs(result, "taskIds")...)
		return
	}
}

var canvasAgentActionTitles = map[string]string{
	"get_canvas_summary": "读取画布概览", "get_selected_nodes": "读取选中节点", "get_node": "读取节点",
	"get_upstream_nodes": "读取上游节点", "get_downstream_nodes": "读取下游节点", "get_connected_nodes": "读取关联节点",
	"read_skill": "读取技能", "read_skill_file": "读取技能文件", "get_generation_config": "读取生成配置",
	"read_result":         "读取执行结果",
	"get_generation_task": "查询媒体任务", "get_media_task_status": "查询媒体任务状态", "set_agent_state": "更新创作阶段",
	"update_plan": "更新执行计划", "create_primary_script_node": "创建主剧本", "create_text_node": "创建文本节点",
	"update_text_node": "更新文本节点", "update_node": "更新节点", "delete_node": "删除节点",
	"create_connection": "创建连线", "delete_connection": "删除连线", "create_group": "创建分组", "arrange_nodes": "整理节点布局",
	"generate_image": "提交图片生成", "edit_image": "提交图片编辑", "generate_video": "提交视频生成", "generate_audio": "提交音频生成",
}

// agentActionBlock is display-only: no raw arguments, protocol envelopes, configs,
// provider responses, prompts, skill content, media URLs, or raw error strings.
// The caller owns identity/order and applies the approval waiting transition.
func agentActionBlock(action AgentAction, result AgentToolResult, err error) model.CanvasAgentBlock {
	block := model.CanvasAgentBlock{Kind: "tool", Tool: action.Name, Title: canvasAgentActionTitles[action.Name], Status: "running"}
	if block.Title == "" {
		block.Title = "画布操作"
	}
	if action.Name == "update_plan" {
		block.Kind = "plan"
	}
	for _, key := range []string{"nodeId", "fromNodeId", "toNodeId"} {
		block.NodeIDs = appendCanvasAgentProgressIDs(block.NodeIDs, stringArg(action.Arguments, key))
	}
	for _, key := range []string{"nodeIds", "sourceNodeIds", "approvedNodeIds", "referenceNodeIds"} {
		block.NodeIDs = appendCanvasAgentProgressIDs(block.NodeIDs, stringArgs(action.Arguments, key)...)
	}
	if result != nil {
		for _, key := range []string{"nodeId", "groupId"} {
			block.NodeIDs = appendCanvasAgentProgressIDs(block.NodeIDs, stringArg(result, key))
		}
		for _, key := range []string{"nodeIds", "createdNodeIds", "deletedNodeIds", "arrangedNodeIds", "mediaNodeIds"} {
			block.NodeIDs = appendCanvasAgentProgressIDs(block.NodeIDs, stringArgs(result, key)...)
		}
		if isCanvasAgentMediaAction(action.Name) {
			if mediaNodeIDs := stringArgs(result, "mediaNodeIds"); len(mediaNodeIDs) > 0 {
				block.NodeIDs = mediaNodeIDs
			}
		}
		if result["ok"] == true {
			block.TaskIDs = appendCanvasAgentProgressIDs(block.TaskIDs, stringArg(result, "taskId"))
		}
		block.TaskIDs = appendCanvasAgentProgressIDs(block.TaskIDs, stringArgs(result, "taskIds")...)
		if media, ok := result["media"].(*model.CanvasAgentMediaProgress); ok && media != nil {
			copy := *media
			block.Media = &copy
		}
	}
	if err != nil {
		block.Status, block.Details = "error", "操作未完成，请查看最终错误说明"
		if errors.Is(err, context.Canceled) {
			block.Status, block.Details = "cancelled", "操作已停止"
		} else if errors.Is(err, context.DeadlineExceeded) {
			block.Details = "操作超时，未完成"
		}
		return block
	}
	if result == nil {
		return block
	}
	if result["ok"] != true {
		block.Status, block.Details = "error", canvasAgentFailureSummary(stringArg(result, "code"))
		return block
	}
	block.Status = "success"
	switch action.Name {
	case "update_plan":
		plan, _ := result["plan"].([]model.CanvasAgentPlanItem)
		block.Text = stringArg(result, "explanation")
		block.Details = fmt.Sprintf("已更新 %d 项计划", len(plan))
	case "generate_image", "edit_image", "generate_video", "generate_audio":
		if result["submitted"] != true {
			block.Status, block.Details = "waiting", "媒体节点已创建，等待手动提交生成"
		} else if block.Media != nil {
			block.Details = fmt.Sprintf("媒体任务：%d 项，%d 项完成，%d 项失败，%d 项待完成", block.Media.Total, block.Media.Completed, block.Media.Failed, block.Media.Pending)
			if block.Media.Pending > 0 {
				block.Status = "running"
			} else if block.Media.Failed > 0 {
				block.Status = "error"
			}
		} else {
			block.Status, block.Details = "running", "媒体任务已提交，等待生成结果"
		}
	case "get_generation_task", "get_media_task_status":
		block.Details = "任务状态：" + canvasAgentTaskStatusSummary(stringArg(result, "status"))
	case "get_canvas_summary", "get_selected_nodes", "get_upstream_nodes", "get_downstream_nodes":
		block.Details = fmt.Sprintf("已读取 %d 个节点", canvasAgentResultListLength(result["nodes"]))
	case "get_connected_nodes":
		block.Details = fmt.Sprintf("已读取 %d 个上游节点、%d 个下游节点", canvasAgentResultListLength(result["upstream"]), canvasAgentResultListLength(result["downstream"]))
	case "get_node":
		block.Details = "已读取节点摘要"
	case "read_skill":
		block.Details = "已读取所选技能"
	case "read_skill_file":
		block.Details = "已读取所选技能文件"
	case "read_result":
		block.Details = "已读取执行结果片段"
	case "get_generation_config":
		block.Details = "已读取生成配置（不展示凭据）"
	case "set_agent_state":
		block.Details = "已更新创作阶段"
	default:
		if title := stringArg(action.Arguments, "title"); title != "" {
			characters := 0
			for offset := range title {
				if characters == 80 {
					title = title[:offset] + "…"
					break
				}
				characters++
			}
			block.Details = "已完成「" + title + "」"
		} else {
			block.Details = "画布操作已完成"
		}
	}
	return block
}

func canvasAgentFailureSummary(code string) string {
	switch code {
	case "approval_required", "approval_rejected":
		return "删除未获批准，未执行删除"
	case "node_not_found":
		return "引用的节点不存在，操作未执行"
	case "task_not_found":
		return "引用的媒体任务不存在，计划未更新"
	case "plan_item_not_found":
		return "关联的计划项不存在，媒体任务未提交"
	case "media_not_completed":
		return "关联媒体尚未全部生成成功，计划未标记为完成"
	case "skill_not_selected", "skill_file_not_found":
		return "所选技能或技能文件不可用"
	case "invalid_node_type", "not_media_node":
		return "节点类型不支持此操作"
	case "image_reference_required":
		return "缺少可用的参考图片，未提交图片编辑"
	case "unsupported_duration":
		return "当前模型不支持所选视频时长"
	case "invalid_phase":
		return "创作阶段不能回退"
	case "duplicate_connection", "cycle_connection", "self_connection", "invalid_connection":
		return "连线不符合画布规则，未创建连线"
	case "connection_not_found":
		return "引用的连线不存在"
	case "invalid_group":
		return "所选节点不满足分组条件"
	default:
		return "操作失败，未返回成功结果"
	}
}

func canvasAgentTaskStatusSummary(status string) string {
	switch status {
	case "success", "completed":
		return "已完成"
	case "failed", "error":
		return "失败"
	case "cancelled":
		return "已停止"
	case "interrupted":
		return "已中断"
	case "queued", "pending":
		return "排队中"
	case "processing", "loading", "running":
		return "生成中"
	case "idle":
		return "未提交"
	default:
		return "不可用"
	}
}

func canvasAgentResultListLength(value any) int {
	switch values := value.(type) {
	case []any:
		return len(values)
	case []map[string]any:
		return len(values)
	default:
		return 0
	}
}

func appendCanvasAgentProgressIDs(ids []string, values ...string) []string {
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		found := false
		for _, id := range ids {
			if id == value {
				found = true
				break
			}
		}
		if !found {
			ids = append(ids, value)
		}
	}
	return ids
}
