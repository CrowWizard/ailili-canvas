package service

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/CrowWizard/ailili-canvas/model"
)

func agentRunProgress(run model.CanvasAgentRun) ([]model.CanvasAgentBlock, []model.CanvasAgentPlanItem) {
	blocks := []model.CanvasAgentBlock{}
	plan := []model.CanvasAgentPlanItem{}
	_ = json.Unmarshal([]byte(run.Blocks), &blocks)
	_ = json.Unmarshal([]byte(run.Plan), &plan)
	if blocks == nil {
		blocks = []model.CanvasAgentBlock{}
	}
	if plan == nil {
		plan = []model.CanvasAgentPlanItem{}
	}
	reconcileAgentProgress(blocks, plan, agentObject(run.Project))
	return blocks, plan
}

func (r *canvasAgentRun) addBlockLocked(block model.CanvasAgentBlock) int {
	block.RunID = r.run.ID
	block.Order = len(r.blocks)
	if block.ID == "" {
		block.ID = newID("block")
	}
	r.blocks = append(r.blocks, block)
	return len(r.blocks) - 1
}

func (r *canvasAgentRun) emitBlockLocked(index int) {
	_ = r.publishLocked("block", map[string]any{"runId": r.run.ID, "block": r.blocks[index]})
}

func (r *canvasAgentRun) appendTextLocked(text string) {
	if text == "" {
		return
	}
	index := -1
	if r.currentTextID != "" {
		for i := range r.blocks {
			if r.blocks[i].ID == r.currentTextID {
				index = i
				break
			}
		}
	}
	if index < 0 {
		index = r.addBlockLocked(model.CanvasAgentBlock{Kind: "commentary", Status: "running"})
		r.currentTextID = r.blocks[index].ID
	}
	r.blocks[index].Text += text
	r.emitBlockLocked(index)
}

func (r *canvasAgentRun) closeTextLocked() {
	if r.currentTextID == "" {
		return
	}
	for i := range r.blocks {
		if r.blocks[i].ID == r.currentTextID {
			r.blocks[i].Status = "success"
			r.currentTextID = ""
			r.emitBlockLocked(i)
			return
		}
	}
	r.currentTextID = ""
}

func (r *canvasAgentRun) finishProgressLocked(status, message, answer string) {
	// Terminal projection may be reached once by cancel and again by RunOnce return.
	for _, block := range r.blocks {
		if block.Kind == "final" || block.Kind == "error" || block.Kind == "stop" {
			return
		}
	}
	for i := range r.blocks {
		if r.blocks[i].Status == "running" || r.blocks[i].Status == "waiting" {
			if len(r.blocks[i].TaskIDs) == 0 {
				r.blocks[i].Status = status
			}
		}
	}
	r.currentTextID = ""
	if answer != "" && status == "success" {
		// A streamed terminal answer is the same public segment as env.Answer, not another copy.
		index := -1
		for i := len(r.blocks) - 1; i >= 0; i-- {
			if r.blocks[i].Kind == "commentary" {
				index = i
				break
			}
		}
		if index >= 0 && strings.TrimSpace(r.blocks[index].Text) == strings.TrimSpace(answer) {
			r.blocks[index].Kind, r.blocks[index].Status = "final", "success"
		} else {
			r.addBlockLocked(model.CanvasAgentBlock{Kind: "final", Status: "success", Text: answer})
		}
		r.run.Text = answer
	} else if status != "success" {
		kind := "error"
		if status == "cancelled" || status == "interrupted" {
			kind = "stop"
		}
		if message == "" {
			message = "执行未完成，已提交操作保留"
		}
		r.addBlockLocked(model.CanvasAgentBlock{Kind: kind, Status: status, Text: message})
	}
	if status != "success" {
		for i := range r.plan {
			if (r.plan[i].Status == "running" || r.plan[i].Status == "pending") && len(r.plan[i].TaskIDs) == 0 {
				if status == "error" {
					r.plan[i].Status = "failed"
				} else {
					r.plan[i].Status = "cancelled"
				}
			}
		}
	}
}

func (r *canvasAgentRun) recordActionProgress(stage string, action AgentAction, result AgentToolResult, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	id := r.run.ID + "_action_" + action.ID
	index := -1
	for i := range r.blocks {
		if r.blocks[i].ID == id {
			index = i
			break
		}
	}
	if stage == "start" {
		block := agentActionBlock(action, nil, nil)
		block.ID = id
		index = r.addBlockLocked(block)
	} else {
		if index < 0 {
			return
		}
		if stage == "waiting" {
			r.blocks[index].Status = "waiting"
		} else {
			block := agentActionBlock(action, result, err)
			block.ID, block.RunID, block.Order = id, r.run.ID, r.blocks[index].Order
			r.blocks[index] = block
			if plan, ok := result["plan"].([]model.CanvasAgentPlanItem); ok {
				r.plan = append([]model.CanvasAgentPlanItem{}, plan...)
				_ = r.publishLocked("plan", map[string]any{"runId": r.run.ID, "plan": r.plan})
			}
			if planID := agentString(action.Arguments["planItemId"]); planID != "" && block.Status != "error" {
				for i := range r.plan {
					if r.plan[i].ID == planID {
						r.plan[i].NodeIDs = uniqueAgentIDs(append(r.plan[i].NodeIDs, block.NodeIDs...))
						r.plan[i].TaskIDs = uniqueAgentIDs(append(r.plan[i].TaskIDs, block.TaskIDs...))
						r.plan[i].Status = "running"
					}
				}
			}
		}
	}
	r.reconcileProgressLocked()
	r.emitBlockLocked(index)
	if len(r.plan) > 0 {
		_ = r.publishLocked("plan", map[string]any{"runId": r.run.ID, "plan": r.plan})
	}
}

func uniqueAgentIDs(ids []string) []string {
	out := make([]string, 0, len(ids))
	seen := map[string]bool{}
	for _, id := range ids {
		if id != "" && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func (r *canvasAgentRun) reconcileProgressLocked() {
	if r.blocks == nil {
		r.blocks = []model.CanvasAgentBlock{}
	}
	if r.plan == nil {
		r.plan = []model.CanvasAgentPlanItem{}
	}
	reconcileAgentProgress(r.blocks, r.plan, agentObject(r.run.Project))
}

func reconcileAgentProgress(blocks []model.CanvasAgentBlock, plan []model.CanvasAgentPlanItem, project map[string]any) {
	statuses := map[string]string{}
	nodeTasks := map[string][]string{}
	for _, node := range canvasNodes(project) {
		meta := nodeMetadata(node)
		// Batch roots mirror their first child and must not override the child's task state.
		if boolValue(meta["isBatchRoot"]) {
			continue
		}
		nodeID := agentString(node["id"])
		for _, key := range []string{"imageTaskId", "videoTaskId", "audioTaskId"} {
			if id := agentString(meta[key]); id != "" {
				statuses[id] = agentString(meta["status"])
				nodeTasks[nodeID] = append(nodeTasks[nodeID], id)
			}
		}
	}
	progress := func(ids []string) *model.CanvasAgentMediaProgress {
		p := &model.CanvasAgentMediaProgress{Total: len(ids)}
		for _, id := range ids {
			switch statuses[id] {
			case "success", "completed":
				p.Completed++
			case "error", "failed", "cancelled", "interrupted", "":
				p.Failed++
			default:
				p.Pending++
			}
		}
		return p
	}
	for i := range blocks {
		if len(blocks[i].TaskIDs) == 0 {
			continue
		}
		p := progress(blocks[i].TaskIDs)
		blocks[i].Media = p
		if !isCanvasAgentMediaAction(blocks[i].Tool) {
			continue
		}
		blocks[i].Details = fmt.Sprintf("媒体任务：%d 项，%d 项完成，%d 项失败，%d 项待完成", p.Total, p.Completed, p.Failed, p.Pending)
		switch {
		case p.Pending > 0:
			blocks[i].Status = "running"
		case p.Failed > 0:
			blocks[i].Status = "error"
		default:
			blocks[i].Status = "success"
		}
	}
	for i := range plan {
		for _, id := range plan[i].NodeIDs {
			plan[i].TaskIDs = uniqueAgentIDs(append(plan[i].TaskIDs, nodeTasks[id]...))
		}
		if len(plan[i].TaskIDs) == 0 {
			continue
		}
		p := progress(plan[i].TaskIDs)
		switch {
		case p.Pending > 0:
			plan[i].Status = "running"
		case p.Failed > 0:
			plan[i].Status = "failed"
		default:
			plan[i].Status = "completed"
		}
	}
}
