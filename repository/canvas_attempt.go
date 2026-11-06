package repository

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/CrowWizard/canvas/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func CreateCanvasAttempt(attempt model.CanvasGenerationAttempt) (model.CanvasGenerationAttempt, error) {
	db, err := DB()
	if err != nil {
		return attempt, err
	}
	err = createCanvasAttempt(db, attempt)
	return attempt, err
}

func createCanvasAttempt(db *gorm.DB, attempt model.CanvasGenerationAttempt) error {
	if attempt.ID == "" || attempt.NodeID == "" || attempt.Status != "queued" || attempt.Progress != 0 ||
		(attempt.Kind != "image" && attempt.Kind != "audio" && attempt.Kind != "video") {
		return errors.New("生成尝试初始状态无效")
	}
	scope := CanvasGraphScope{attempt.UserID, attempt.ProjectID}
	return db.Transaction(func(tx *gorm.DB) error {
		if err := lockCanvasProject(tx, scope.UserID, scope.ProjectID); err != nil {
			return err
		}
		if _, err := canvasGraphProject(tx, scope); err != nil {
			return err
		}
		var node model.CanvasNode
		if err := tx.Where("user_id = ? AND project_id = ? AND id = ? AND deleted_at = ''",
			scope.UserID, scope.ProjectID, attempt.NodeID).First(&node).Error; err != nil {
			return err
		}
		var existing model.CanvasGenerationAttempt
		if attempt.Kind == "audio" && node.NodeType != "audio" {
			return errors.New("音频生成必须绑定音频节点")
		}
		if attempt.Kind == "image" && node.NodeType != "image" && node.NodeType != "panorama" {
			return errors.New("图片生成必须绑定图片或全景节点")
		}
		if attempt.Kind == "video" && node.NodeType != "video" {
			return errors.New("视频生成必须绑定视频节点")
		}
		err := tx.Where("id = ?", attempt.ID).First(&existing).Error
		if err == nil {
			if existing.UserID != attempt.UserID || existing.ProjectID != attempt.ProjectID ||
				existing.NodeID != attempt.NodeID || existing.Kind != attempt.Kind ||
				existing.RequestJSON != attempt.RequestJSON {
				return errors.New("任务 ID 已被其他请求使用")
			}
			return errors.New("任务已经受理，请查询原任务")
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if attempt.Kind == "video" {
			var blocked int64
			if err := tx.Model(&model.CanvasGenerationAttempt{}).
				Where("user_id = ? AND project_id = ? AND node_id = ? AND kind = ?",
					scope.UserID, scope.ProjectID, node.ID, "video").
				Where("status NOT IN ?", []string{"failed", "cancelled"}).Count(&blocked).Error; err != nil {
				return err
			}
			if blocked != 0 {
				return errors.New("原视频任务未确认失败或取消，请查询原任务；新的创作请使用新节点")
			}
		}
		if node.CurrentAttemptID != "" {
			var active int64
			if err := tx.Model(&model.CanvasGenerationAttempt{}).
				Where("id = ? AND user_id = ? AND project_id = ? AND node_id = ?",
					node.CurrentAttemptID, scope.UserID, scope.ProjectID, node.ID).
				Where("status NOT IN ? AND (status = ? OR dispatch_started_at <> '')",
					[]string{"completed", "failed", "cancelled"}, "processing").Count(&active).Error; err != nil {
				return err
			}
			if active != 0 {
				return errors.New("原任务仍在处理或结果尚未确认，请查询原任务，不要重复生成")
			}
		}
		if err := tx.Create(&attempt).Error; err != nil {
			return err
		}
		if err := addCanvasStorageRefs(tx, scope.UserID, model.StorageRefCanvasGenerationAttempt,
			attempt.ID, attempt.InputObjectIDs); err != nil {
			return err
		}
		if node.CurrentAttemptID != "" {
			if err := tx.Model(&model.CanvasGenerationAttempt{}).
				Where("id = ? AND user_id = ? AND project_id = ? AND node_id = ?",
					node.CurrentAttemptID, scope.UserID, scope.ProjectID, node.ID).
				Update("superseded_by_id", attempt.ID).Error; err != nil {
				return err
			}
		}
		if err := tx.Model(&model.CanvasNode{}).
			Where("user_id = ? AND project_id = ? AND id = ? AND deleted_at = ''",
				scope.UserID, scope.ProjectID, node.ID).Update("current_attempt_id", attempt.ID).Error; err != nil {
			return err
		}
		return advanceCanvasRuntimeRevision(tx, scope)
	})
}

// 调用方持有项目锁，版本随任务事务提交，不受内容或视图的 CAS 影响。
func advanceCanvasRuntimeRevision(tx *gorm.DB, scope CanvasGraphScope) error {
	return tx.Model(&model.CanvasProject{}).Where("user_id = ? AND id = ?", scope.UserID, scope.ProjectID).
		UpdateColumn("runtime_revision", gorm.Expr("runtime_revision + 1")).Error
}

type CanvasAttemptResult struct {
	Status               string
	ProviderTaskID       string
	ProviderStatus       string
	ProviderResponseJSON string
	Progress             int
	StartedAt            string
	CompletedAt          string
	UpdatedAt            string
	ErrorCode            string
	ErrorMessage         string
	BillingID            string
	Outputs              []model.CanvasGenerationOutput
}

// 终态和输出在一个事务中提交，旧尝试仅保留历史，不修改节点内容。
func SaveCanvasAttemptResult(scope CanvasGraphScope, id string, result CanvasAttemptResult) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return saveCanvasAttemptResult(db, scope, id, result)
}

func saveCanvasAttemptResult(db *gorm.DB, scope CanvasGraphScope, id string, result CanvasAttemptResult) error {
	switch result.Status {
	case "queued", "processing", "completed", "failed", "cancelled":
	default:
		return errors.New("生成状态无效")
	}
	if id == "" || scope.UserID == "" || scope.ProjectID == "" || result.Progress < 0 || result.Progress > 100 ||
		(result.Status != "completed" && len(result.Outputs) > 0) {
		return errors.New("生成尝试更新无效")
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if err := lockCanvasProject(tx, scope.UserID, scope.ProjectID); err != nil {
			return err
		}
		var attempt model.CanvasGenerationAttempt
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND user_id = ? AND project_id = ?", id, scope.UserID, scope.ProjectID).
			First(&attempt).Error; err != nil {
			return err
		}
		if attempt.Status == "completed" || attempt.Status == "failed" || attempt.Status == "cancelled" {
			return nil
		}
		if attempt.Status == "processing" && result.Status == "queued" {
			return nil
		}
		if result.Progress < attempt.Progress && result.Status == attempt.Status {
			result.Progress = attempt.Progress
		}
		if result.BillingID != "" && attempt.BillingID != "" && result.BillingID != attempt.BillingID {
			return errors.New("生成尝试不能更换账单")
		}
		if result.ProviderTaskID != "" && attempt.ProviderTaskID != "" &&
			result.ProviderTaskID != attempt.ProviderTaskID {
			return errors.New("生成尝试不能更换上游任务")
		}
		if !canvasAttemptResultChanged(attempt, result) {
			return nil
		}
		if result.Status == "completed" {
			if len(result.Outputs) == 0 {
				return errors.New("生成成功必须保存输出")
			}
			if err := saveCanvasAttemptOutputs(tx, attempt, result.Outputs); err != nil {
				return err
			}
			result.Progress = 100
		}
		updates := map[string]any{"status": result.Status, "progress": result.Progress,
			"provider_status": result.ProviderStatus, "provider_response_json": result.ProviderResponseJSON,
			"error_code": result.ErrorCode, "error_message": result.ErrorMessage,
			"updated_at": result.UpdatedAt}
		if result.ProviderTaskID != "" {
			updates["provider_task_id"] = result.ProviderTaskID
		}
		if result.StartedAt != "" && attempt.StartedAt == "" {
			updates["started_at"] = result.StartedAt
		}
		if result.CompletedAt != "" {
			updates["completed_at"] = result.CompletedAt
		}
		if result.BillingID != "" {
			updates["billing_id"] = result.BillingID
		}
		if err := tx.Model(&attempt).Updates(updates).Error; err != nil {
			return err
		}
		return advanceCanvasRuntimeRevision(tx, scope)
	})
}

func canvasAttemptResultChanged(attempt model.CanvasGenerationAttempt, result CanvasAttemptResult) bool {
	return attempt.Status != result.Status || attempt.Progress != result.Progress ||
		attempt.ProviderStatus != result.ProviderStatus || attempt.ProviderResponseJSON != result.ProviderResponseJSON ||
		attempt.ErrorCode != result.ErrorCode || attempt.ErrorMessage != result.ErrorMessage ||
		(result.ProviderTaskID != "" && attempt.ProviderTaskID != result.ProviderTaskID) ||
		(result.StartedAt != "" && attempt.StartedAt == "") ||
		(result.CompletedAt != "" && attempt.CompletedAt != result.CompletedAt) ||
		(result.BillingID != "" && attempt.BillingID != result.BillingID)
}

func saveCanvasAttemptOutputs(tx *gorm.DB, attempt model.CanvasGenerationAttempt,
	outputs []model.CanvasGenerationOutput) error {
	for _, output := range outputs {
		if err := validateCanvasStoredOutput(output); err != nil {
			return err
		}
		output.AttemptID, output.NodeID = attempt.ID, attempt.NodeID
		if output.StorageObjectID != "" {
			var object model.StorageObject
			if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).
				Where("id = ? AND created_by = ? AND deleted_at = ''", output.StorageObjectID, attempt.UserID).
				First(&object).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return errors.New("生成输出文件不存在或无权访问")
				}
				return err
			}
		}
		if err := tx.Create(&output).Error; err != nil {
			return err
		}
		if output.StorageObjectID == "" {
			continue
		}
		ref := model.StorageObjectRef{UserID: attempt.UserID, ObjectID: output.StorageObjectID,
			RefType: model.StorageRefCanvasGenerationOutput, RefID: output.ID}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&ref).Error; err != nil {
			return err
		}
	}
	return nil
}

func validateCanvasStoredOutput(output model.CanvasGenerationOutput) error {
	switch output.Role {
	case "primary", "subtitle", "download", "thumbnail", "preview", "additional":
	default:
		return errors.New("生成输出角色无效")
	}
	if output.ID == "" || output.Ordinal < 0 || output.Bytes < 0 || output.Width < 0 ||
		output.Height < 0 || output.DurationMs < 0 {
		return errors.New("生成输出编号或尺寸无效")
	}
	hasObject, hasInline := output.StorageObjectID != "", output.InlineValue != ""
	if hasObject == hasInline || (hasInline && !strings.HasPrefix(output.MimeType, "text/")) {
		return errors.New("生成输出必须关联文件或内联文本")
	}
	if output.MetadataJSON != "" {
		var metadata map[string]json.RawMessage
		if json.Unmarshal([]byte(output.MetadataJSON), &metadata) != nil || metadata == nil {
			return errors.New("生成输出元数据必须是对象")
		}
	}
	return nil
}

func RequestCanvasAttemptCancel(scope CanvasGraphScope, id, at string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return requestCanvasAttemptCancel(db, scope, id, at)
}

func requestCanvasAttemptCancel(db *gorm.DB, scope CanvasGraphScope, id, at string) error {
	if scope.UserID == "" || scope.ProjectID == "" || id == "" || at == "" {
		return errors.New("停止任务参数无效")
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if err := lockCanvasProject(tx, scope.UserID, scope.ProjectID); err != nil {
			return err
		}
		if _, err := canvasGraphProject(tx, scope); err != nil {
			return err
		}
		var attempt model.CanvasGenerationAttempt
		if err := tx.Where("id = ? AND user_id = ? AND project_id = ?", id, scope.UserID, scope.ProjectID).
			First(&attempt).Error; err != nil {
			return err
		}
		if attempt.CancelRequestedAt != "" || attempt.Status == "completed" ||
			attempt.Status == "failed" || attempt.Status == "cancelled" {
			return nil
		}
		if err := tx.Model(&attempt).Update("cancel_requested_at", at).Error; err != nil {
			return err
		}
		return advanceCanvasRuntimeRevision(tx, scope)
	})
}

func ListCanvasOutputStorageRefs() ([]model.StorageObjectRef, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var refs []model.StorageObjectRef
	err = db.Table("canvas_generation_outputs AS outputs").
		Select("outputs.storage_object_id AS object_id, attempts.user_id, outputs.id AS ref_id, ? AS ref_type",
			model.StorageRefCanvasGenerationOutput).
		Joins("JOIN canvas_generation_attempts AS attempts ON attempts.id = outputs.attempt_id").
		Where("outputs.storage_object_id <> ''").Find(&refs).Error
	return refs, err
}
