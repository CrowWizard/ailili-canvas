package repository

import (
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/CrowWizard/ailili-canvas/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func CreateCanvasAgentSession(item model.CanvasAssistantSession) (model.CanvasAssistantSession, error) {
	db, err := DB()
	if err != nil {
		return item, err
	}
	if strings.TrimSpace(item.ID) == "" {
		item.ID = "cas_" + uuid.NewString()
	}
	if item.CreatedAt == "" {
		item.CreatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	}
	if item.UpdatedAt == "" {
		item.UpdatedAt = item.CreatedAt
	}
	return item, db.Create(&item).Error
}

func GetCanvasAgentSession(id, userID, guestHash string) (model.CanvasAssistantSession, bool, error) {
	db, err := DB()
	if err != nil {
		return model.CanvasAssistantSession{}, false, err
	}
	var item model.CanvasAssistantSession
	q := db.Where("id = ?", strings.TrimSpace(id))
	if strings.TrimSpace(userID) != "" {
		q = q.Where("user_id = ?", strings.TrimSpace(userID))
	} else {
		q = q.Where("guest_token_hash = ?", strings.TrimSpace(guestHash))
	}
	err = q.First(&item).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.CanvasAssistantSession{}, false, nil
	}
	return item, err == nil, err
}

func ListCanvasAgentSessions(userID, guestHash string, local *bool, projectID string) ([]model.CanvasAssistantSession, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	q := db.Model(&model.CanvasAssistantSession{})
	if strings.TrimSpace(userID) != "" {
		q = q.Where("user_id = ?", strings.TrimSpace(userID))
	} else {
		q = q.Where("guest_token_hash = ?", strings.TrimSpace(guestHash))
	}
	if local != nil {
		q = q.Where("local = ?", *local)
	}
	if strings.TrimSpace(projectID) != "" {
		q = q.Where("project_id = ?", strings.TrimSpace(projectID))
	}
	var items []model.CanvasAssistantSession
	err = q.Order("updated_at DESC").Find(&items).Error
	return items, err
}

func SaveCanvasAgentSession(item model.CanvasAssistantSession) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return db.Model(&model.CanvasAssistantSession{}).Where("id = ?", item.ID).Updates(map[string]any{
		"title": item.Title, "messages": item.Messages, "active_skill_ids": item.ActiveSkillIDs,
		"agent_state": item.AgentState, "active_run_id": item.ActiveRunID, "updated_at": item.UpdatedAt,
	}).Error
}

func DeleteCanvasAgentSession(id, userID, guestHash string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	q := db.Where("id = ?", strings.TrimSpace(id))
	if strings.TrimSpace(userID) != "" {
		q = q.Where("user_id = ?", strings.TrimSpace(userID))
	} else {
		q = q.Where("guest_token_hash = ?", strings.TrimSpace(guestHash))
	}
	return q.Delete(&model.CanvasAssistantSession{}).Error
}

func CreateCanvasAgentRun(item model.CanvasAgentRun) (model.CanvasAgentRun, error) {
	db, err := DB()
	if err != nil {
		return item, err
	}
	if strings.TrimSpace(item.ID) == "" {
		item.ID = "car_" + uuid.NewString()
	}
	if item.CreatedAt == "" {
		item.CreatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	}
	if item.UpdatedAt == "" {
		item.UpdatedAt = item.CreatedAt
	}
	return item, db.Create(&item).Error
}

func GetCanvasAgentRun(id, userID, guestHash string) (model.CanvasAgentRun, bool, error) {
	db, err := DB()
	if err != nil {
		return model.CanvasAgentRun{}, false, err
	}
	var item model.CanvasAgentRun
	q := db.Where("id = ?", strings.TrimSpace(id))
	if strings.TrimSpace(userID) != "" {
		q = q.Where("user_id = ?", strings.TrimSpace(userID))
	} else {
		q = q.Where("guest_token_hash = ?", strings.TrimSpace(guestHash))
	}
	err = q.First(&item).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.CanvasAgentRun{}, false, nil
	}
	return item, err == nil, err
}

func SaveCanvasAgentRun(item model.CanvasAgentRun) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return db.Model(&model.CanvasAgentRun{}).Where("id = ?", item.ID).Updates(map[string]any{
		"status": item.Status, "text": item.Text, "reasoning_text": item.ReasoningText, "activity": item.Activity,
		"blocks": item.Blocks, "plan": item.Plan,
		"error": item.Error, "project": item.Project, "state": item.State, "approval": item.Approval,
		"event_id": item.EventID, "cancel_requested": item.CancelRequested, "updated_at": item.UpdatedAt,
	}).Error
}

func AppendCanvasAgentEvent(item model.CanvasAgentEvent) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return db.Create(&item).Error
}

func ListCanvasAgentEvents(runID string, after int64) ([]model.CanvasAgentEvent, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var items []model.CanvasAgentEvent
	err = db.Where("run_id = ? AND id > ?", strings.TrimSpace(runID), after).Order("id ASC").Find(&items).Error
	return items, err
}

func CreateCanvasAgentGuest(item model.CanvasAgentGuest) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return db.Create(&item).Error
}
func GetCanvasAgentGuest(hash string) (model.CanvasAgentGuest, bool, error) {
	db, err := DB()
	if err != nil {
		return model.CanvasAgentGuest{}, false, err
	}
	var item model.CanvasAgentGuest
	err = db.Where("token_hash = ? AND expires_at > ?", strings.TrimSpace(hash), time.Now().UTC().Format(time.RFC3339Nano)).First(&item).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.CanvasAgentGuest{}, false, nil
	}
	return item, err == nil, err
}
func DeleteExpiredCanvasAgentGuests(now string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return db.Where("expires_at <= ?", now).Delete(&model.CanvasAgentGuest{}).Error
}
func MarkCanvasAgentRunCancel(id, userID, guestHash, updatedAt string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	q := db.Model(&model.CanvasAgentRun{}).Where("id = ? AND status IN ?", id, []string{"running", "waiting", "interrupted"})
	if userID != "" {
		q = q.Where("user_id = ?", userID)
	} else {
		q = q.Where("guest_token_hash = ?", guestHash)
	}
	return q.Updates(map[string]any{"cancel_requested": true, "updated_at": updatedAt}).Error
}

func ClaimCanvasAgentRun(run model.CanvasAgentRun, skills []string, refs []map[string]any) (model.CanvasAgentRun, model.CanvasAssistantSession, error) {
	db, e := DB()
	if e != nil {
		return run, model.CanvasAssistantSession{}, e
	}
	var sess model.CanvasAssistantSession
	e = db.Transaction(func(tx *gorm.DB) error {
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&sess, "id = ?", run.SessionID).Error; e != nil {
			return e
		}
		if sess.ActiveRunID != "" {
			var old model.CanvasAgentRun
			if e := tx.First(&old, "id = ?", sess.ActiveRunID).Error; e != nil && !errors.Is(e, gorm.ErrRecordNotFound) {
				return e
			}
			if old.Status == "running" || old.Status == "waiting" {
				return errors.New("会话已有运行中的任务")
			}
		}
		run.ID = "car_" + uuid.NewString()
		if e := tx.Create(&run).Error; e != nil {
			return e
		}
		var messages []map[string]any
		_ = json.Unmarshal([]byte(sess.Messages), &messages)
		messages = append(messages, map[string]any{"id": run.ID + "_user", "runId": run.ID, "role": "user", "text": run.Prompt, "skillIds": skills, "references": refs}, map[string]any{"id": run.ID + "_assistant", "runId": run.ID, "role": "assistant", "text": "", "blocks": []model.CanvasAgentBlock{}, "plan": []model.CanvasAgentPlanItem{}, "eventId": 0, "status": "running"})
		b, e := json.Marshal(messages)
		if e != nil {
			return e
		}
		sk, e := json.Marshal(skills)
		if e != nil {
			return e
		}
		sess.Messages = string(b)
		sess.ActiveSkillIDs = string(sk)
		sess.ActiveRunID = run.ID
		sess.LastRunID = run.ID
		sess.UpdatedAt = run.UpdatedAt
		return tx.Model(&sess).Updates(map[string]any{"messages": sess.Messages, "active_skill_ids": sess.ActiveSkillIDs, "active_run_id": sess.ActiveRunID, "last_run_id": sess.LastRunID, "updated_at": sess.UpdatedAt}).Error
	})
	return run, sess, e
}
func CommitCanvasAgentProjection(run model.CanvasAgentRun, sess model.CanvasAssistantSession, event model.CanvasAgentEvent) error {
	db, e := DB()
	if e != nil {
		return e
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if e := tx.Model(&model.CanvasAgentRun{}).Where("id = ?", run.ID).Updates(map[string]any{"status": run.Status, "text": run.Text, "blocks": run.Blocks, "plan": run.Plan, "activity": run.Activity, "error": run.Error, "project": run.Project, "state": run.State, "approval": run.Approval, "event_id": run.EventID, "cancel_requested": run.CancelRequested, "updated_at": run.UpdatedAt}).Error; e != nil {
			return e
		}
		var current model.CanvasAssistantSession
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&current, "id = ?", sess.ID).Error; e != nil {
			return e
		}
		var messages []map[string]any
		var updates []map[string]any
		_ = json.Unmarshal([]byte(current.Messages), &messages)
		_ = json.Unmarshal([]byte(sess.Messages), &updates)
		for _, m := range messages {
			for _, u := range updates {
				if m["id"] == u["id"] && m["id"] == run.ID+"_assistant" {
					for k, v := range u {
						m[k] = v
					}
				}
			}
		}
		b, e := json.Marshal(messages)
		if e != nil {
			return e
		}
		values := map[string]any{"messages": string(b), "updated_at": sess.UpdatedAt}
		if current.ActiveRunID == run.ID {
			values["agent_state"] = sess.AgentState
			values["active_run_id"] = sess.ActiveRunID
		}
		if e := tx.Model(&current).Updates(values).Error; e != nil {
			return e
		}
		return tx.Create(&event).Error
	})
}
func RenameCanvasAgentSession(id, title, now string) error {
	db, e := DB()
	if e != nil {
		return e
	}
	return db.Model(&model.CanvasAssistantSession{}).Where("id = ?", id).Updates(map[string]any{"title": title, "updated_at": now}).Error
}
func InterruptCanvasAgentRuns(now string) error {
	db, e := DB()
	if e != nil {
		return e
	}
	return db.Transaction(func(tx *gorm.DB) error {
		var runs []model.CanvasAgentRun
		if e := tx.Where("status IN ?", []string{"running", "waiting"}).Find(&runs).Error; e != nil {
			return e
		}
		for _, run := range runs {
			run.Status = "interrupted"
			run.Error = "服务重启中断了执行；已提交操作保留，旧审批与未确定操作不会自动重放，请重新发起请求"
			run.Approval = ""
			run.Activity = ""
			run.UpdatedAt = now
			var blocks []model.CanvasAgentBlock
			var plan []model.CanvasAgentPlanItem
			_ = json.Unmarshal([]byte(run.Blocks), &blocks)
			_ = json.Unmarshal([]byte(run.Plan), &plan)
			for i := range blocks {
				if (blocks[i].Status == "running" || blocks[i].Status == "waiting") && len(blocks[i].TaskIDs) == 0 {
					blocks[i].Status = "interrupted"
				}
			}
			for i := range plan {
				if (plan[i].Status == "running" || plan[i].Status == "pending") && len(plan[i].TaskIDs) == 0 {
					plan[i].Status = "cancelled"
				}
			}
			blocks = append(blocks, model.CanvasAgentBlock{ID: run.ID + "_interrupted", RunID: run.ID, Order: len(blocks), Kind: "stop", Status: "interrupted", Text: run.Error})
			encodedBlocks, _ := json.Marshal(blocks)
			encodedPlan, _ := json.Marshal(plan)
			run.Blocks, run.Plan = string(encodedBlocks), string(encodedPlan)
			if e := tx.Save(&run).Error; e != nil {
				return e
			}
			var sess model.CanvasAssistantSession
			if e := tx.First(&sess, "id = ?", run.SessionID).Error; e != nil {
				if errors.Is(e, gorm.ErrRecordNotFound) {
					continue
				}
				return e
			}
			var messages []map[string]any
			_ = json.Unmarshal([]byte(sess.Messages), &messages)
			for _, m := range messages {
				if m["id"] == run.ID+"_assistant" {
					m["status"] = "error"
					m["activity"] = run.Error
					m["text"] = run.Text
					m["runId"], m["blocks"], m["plan"] = run.ID, blocks, plan
				}
			}
			b, e := json.Marshal(messages)
			if e != nil {
				return e
			}
			if e := tx.Model(&sess).Updates(map[string]any{"active_run_id": "", "messages": string(b), "updated_at": now}).Error; e != nil {
				return e
			}
		}
		return nil
	})
}
func CleanupCanvasAgentGuests(now string) error {
	db, e := DB()
	if e != nil {
		return e
	}
	return db.Transaction(func(tx *gorm.DB) error {
		expired := tx.Model(&model.CanvasAssistantSession{}).Select("id").Where("expires_at <> '' AND expires_at <= ?", now)
		runs := tx.Model(&model.CanvasAgentRun{}).Select("id").Where("session_id IN (?)", expired)
		if e := tx.Where("run_id IN (?)", runs).Delete(&model.CanvasAgentEvent{}).Error; e != nil {
			return e
		}
		if e := tx.Where("session_id IN (?)", expired).Delete(&model.CanvasAgentRun{}).Error; e != nil {
			return e
		}
		if e := tx.Where("expires_at <> '' AND expires_at <= ?", now).Delete(&model.CanvasAssistantSession{}).Error; e != nil {
			return e
		}
		if e := tx.Where("expires_at <= ?", now).Delete(&model.CanvasAgentWorkspace{}).Error; e != nil {
			return e
		}
		return tx.Where("expires_at <= ?", now).Delete(&model.CanvasAgentGuest{}).Error
	})
}
func GetCanvasAgentWorkspace(scope, id string) (model.CanvasAgentWorkspace, bool, error) {
	db, e := DB()
	if e != nil {
		return model.CanvasAgentWorkspace{}, false, e
	}
	var w model.CanvasAgentWorkspace
	e = db.First(&w, "scope = ? AND project_id = ? AND expires_at > ?", scope, id, time.Now().UTC().Format(time.RFC3339Nano)).Error
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return w, false, nil
	}
	return w, e == nil, e
}
func SaveCanvasAgentWorkspace(w model.CanvasAgentWorkspace, expected int) (model.CanvasAgentWorkspace, error) {
	db, e := DB()
	if e != nil {
		return w, e
	}
	if expected < 0 {
		return w, db.Create(&w).Error
	}
	result := db.Model(&model.CanvasAgentWorkspace{}).Where("scope = ? AND project_id = ? AND revision = ? AND expires_at > ?", w.Scope, w.ProjectID, expected, time.Now().UTC().Format(time.RFC3339Nano)).Updates(map[string]any{"project": w.Project, "revision": w.Revision, "updated_at": w.UpdatedAt})
	if result.Error != nil {
		return w, result.Error
	}
	if result.RowsAffected != 1 {
		return w, ErrFlowRevisionConflict
	}
	return w, nil
}
func UpdateCanvasAgentMediaState(sessionID string, patches []map[string]any) (string, error) {
	db, e := DB()
	if e != nil {
		return "", e
	}
	var result string
	e = db.Transaction(func(tx *gorm.DB) error {
		var s model.CanvasAssistantSession
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&s, "id = ?", sessionID).Error; e != nil {
			return e
		}
		state := map[string]any{}
		_ = json.Unmarshal([]byte(s.AgentState), &state)
		pending := map[string]bool{}
		completed := map[string]bool{}
		for _, pair := range []struct {
			key string
			set map[string]bool
		}{{"pendingTaskIds", pending}, {"completedTaskIds", completed}} {
			if xs, ok := state[pair.key].([]any); ok {
				for _, x := range xs {
					if id, ok := x.(string); ok {
						pair.set[id] = true
					}
				}
			}
		}
		for _, patch := range patches {
			metadata, _ := patch["metadata"].(map[string]any)
			id, _ := metadata["taskId"].(string)
			if id == "" {
				for _, key := range []string{"imageTaskId", "videoTaskId", "audioTaskId"} {
					if v, ok := metadata[key].(string); ok && v != "" {
						id = v
						break
					}
				}
			}
			if id == "" {
				continue
			}
			status, _ := metadata["status"].(string)
			if status == "success" {
				delete(pending, id)
				completed[id] = true
			} else if status == "error" || status == "failed" || status == "cancelled" {
				delete(pending, id)
			} else if status != "idle" {
				pending[id] = true
			}
		}
		ps := []string{}
		cs := []string{}
		for id := range pending {
			ps = append(ps, id)
		}
		for id := range completed {
			cs = append(cs, id)
		}
		state["pendingTaskIds"] = ps
		state["completedTaskIds"] = cs
		b, e := json.Marshal(state)
		if e != nil {
			return e
		}
		result = string(b)
		return tx.Model(&s).Update("agent_state", result).Error
	})
	return result, e
}
