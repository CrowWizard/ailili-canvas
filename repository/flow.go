package repository

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"time"

	"github.com/CrowWizard/canvas/model"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

var ErrFlowRevisionConflict = errors.New("flow revision conflict")
var ErrCanvasProjectDeleted = errors.New("画布项目已被删除，请保留草稿后另存为新项目")

func lockCanvasProject(tx *gorm.DB, userID, projectID string) error {
	return tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?, 0))", "canvas:"+strings.TrimSpace(userID)+":"+strings.TrimSpace(projectID)).Error
}

func ListUserFlows(userID string) ([]model.Flow, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var flows []model.Flow
	err = db.Where("user_id = ?", strings.TrimSpace(userID)).Order("updated_at DESC").Find(&flows).Error
	return flows, err
}

func GetUserFlow(userID, projectID string) (model.Flow, error) {
	db, err := DB()
	if err != nil {
		return model.Flow{}, err
	}
	var flow model.Flow
	err = db.Where("user_id = ? AND project_id = ?", strings.TrimSpace(userID), strings.TrimSpace(projectID)).First(&flow).Error
	return flow, err
}

func ListUserFlowVersions(userID, projectID string) ([]model.FlowVersion, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var flow model.Flow
	if err := db.Where("user_id = ? AND project_id = ?", strings.TrimSpace(userID), strings.TrimSpace(projectID)).First(&flow).Error; err != nil {
		return nil, err
	}
	var versions []model.FlowVersion
	err = db.Where("flow_id = ?", flow.ID).Order("revision DESC").Find(&versions).Error
	return versions, err
}

func GetUserFlowVersion(userID, projectID string, revision int) (model.Flow, model.FlowVersion, error) {
	db, err := DB()
	if err != nil {
		return model.Flow{}, model.FlowVersion{}, err
	}
	var flow model.Flow
	if err := db.Where("user_id = ? AND project_id = ?", strings.TrimSpace(userID), strings.TrimSpace(projectID)).First(&flow).Error; err != nil {
		return model.Flow{}, model.FlowVersion{}, err
	}
	var version model.FlowVersion
	if err := db.Where("flow_id = ? AND revision = ?", flow.ID, revision).First(&version).Error; err != nil {
		return model.Flow{}, model.FlowVersion{}, err
	}
	return flow, version, nil
}

func SaveCanvasProjectBundle(project model.CanvasProject, flow model.Flow, expectedRevision int, version *model.FlowVersion) (model.CanvasProject, model.Flow, error) {
	db, err := DB()
	if err != nil {
		return model.CanvasProject{}, model.Flow{}, err
	}
	return saveCanvasProjectBundle(db, project, flow, expectedRevision, version)
}

func saveCanvasProjectBundle(db *gorm.DB, project model.CanvasProject, flow model.Flow, expectedRevision int, version *model.FlowVersion) (model.CanvasProject, model.Flow, error) {
	var savedProject model.CanvasProject
	var savedFlow model.Flow
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := lockCanvasProject(tx, project.UserID, project.ID); err != nil {
			return err
		}
		var currentProject model.CanvasProject
		projectErr := tx.Where("user_id = ? AND id = ?", project.UserID, project.ID).First(&currentProject).Error
		if projectErr != nil && !errors.Is(projectErr, gorm.ErrRecordNotFound) {
			return projectErr
		}
		if projectErr == nil && currentProject.DeletedAt != "" {
			return ErrCanvasProjectDeleted
		}

		if projectErr == nil && currentProject.GraphVersion != 0 {
			return ErrCanvasGraphRequired
		}

		var currentFlow model.Flow
		flowErr := tx.Where("user_id = ? AND project_id = ?", flow.UserID, flow.ProjectID).First(&currentFlow).Error
		if flowErr != nil && !errors.Is(flowErr, gorm.ErrRecordNotFound) {
			return flowErr
		}
		flowChanged := true
		if flowErr == nil {
			var incoming, existing map[string]json.RawMessage
			if json.Unmarshal([]byte(flow.Data), &incoming) != nil || json.Unmarshal([]byte(currentFlow.Data), &existing) != nil {
				return errors.New("画布 Flow 数据无效")
			}
			if _, supplied := incoming["config"]; !supplied {
				if config, ok := existing["config"]; ok {
					incoming["config"] = config
				}
			}
			encoded, err := json.Marshal(incoming)
			if err != nil {
				return err
			}
			flow.Data = string(encoded)
			flow.Name = currentProject.Title
			flowChanged = !canvasJSONEqual(currentFlow.Data, flow.Data)
			if currentFlow.Revision != expectedRevision {
				return ErrFlowRevisionConflict
			}
			flow.ID = currentFlow.ID
			flow.CreatedAt = currentFlow.CreatedAt
			flow.Revision = currentFlow.Revision
			if flowChanged {
				flow.Revision = currentFlow.Revision + 1
				result := tx.Model(&model.Flow{}).Where("id = ? AND user_id = ? AND project_id = ? AND revision = ?", currentFlow.ID, flow.UserID, flow.ProjectID, expectedRevision).Updates(map[string]any{
					"name":       flow.Name,
					"data":       flow.Data,
					"revision":   flow.Revision,
					"updated_at": flow.UpdatedAt,
				})
				if result.Error != nil {
					return result.Error
				}
				if result.RowsAffected != 1 {
					return ErrFlowRevisionConflict
				}
			}
		} else {
			if expectedRevision != 0 {
				return ErrFlowRevisionConflict
			}
			flow.Revision = 1
			if err := tx.Create(&flow).Error; err != nil {
				return err
			}
		}

		if projectErr == nil {
			workspace, err := seedCanvasNodeWorkspace(currentProject.WorkspaceData, project.WorkspaceData, currentFlow.Data, flow.Data)
			if err != nil {
				return err
			}
			workspaceChanged := !canvasJSONEqual(workspace, currentProject.WorkspaceData)
			project = currentProject
			project.WorkspaceData = workspace
			if workspaceChanged {
				project.WorkspaceRevision++
			}
			if flowChanged || workspaceChanged {
				project.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
				if err := tx.Model(&model.CanvasProject{}).Where("user_id = ? AND id = ? AND deleted_at = ''", project.UserID, project.ID).Updates(map[string]any{
					"workspace_data": project.WorkspaceData, "workspace_revision": project.WorkspaceRevision, "updated_at": project.UpdatedAt,
				}).Error; err != nil {
					return err
				}
			}
		} else if err := tx.Create(&project).Error; err != nil {
			return err
		}

		if flowChanged {
			if version == nil {
				version = &model.FlowVersion{ID: newFlowRepositoryID("flow-version"), CreatedBy: project.UserID, ChangeType: "autosave", CreatedAt: time.Now().UTC().Format(time.RFC3339Nano)}
			}
			version.FlowID = flow.ID
			version.Revision = flow.Revision
			version.Data = flow.Data
			var existing model.FlowVersion
			versionErr := tx.Where("flow_id = ? AND revision = ?", version.FlowID, version.Revision).First(&existing).Error
			if errors.Is(versionErr, gorm.ErrRecordNotFound) {
				if err := tx.Create(version).Error; err != nil {
					return err
				}
			} else if versionErr != nil {
				return versionErr
			}
		}
		if err := PruneProjectImageOperations(tx, project.UserID, project.ID, flow.Data, false); err != nil {
			return err
		}
		if err := tx.Where("user_id = ? AND id = ?", project.UserID, project.ID).First(&savedProject).Error; err != nil {
			return err
		}
		if err := tx.Where("id = ?", flow.ID).First(&savedFlow).Error; err != nil {
			return err
		}
		return nil
	})
	return savedProject, savedFlow, err
}

func RestoreCanvasFlow(userID, projectID string, expectedRevision int, data, now, userIDForVersion string) (model.Flow, error) {
	db, err := DB()
	if err != nil {
		return model.Flow{}, err
	}
	return restoreCanvasFlow(db, userID, projectID, expectedRevision, data, now, userIDForVersion)
}

func restoreCanvasFlow(db *gorm.DB, userID, projectID string, expectedRevision int, data, now, userIDForVersion string) (model.Flow, error) {
	var saved model.Flow
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := lockCanvasProject(tx, userID, projectID); err != nil {
			return err
		}
		var project model.CanvasProject
		if err := tx.Where("user_id = ? AND id = ? AND deleted_at = ''", userID, projectID).First(&project).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrCanvasProjectDeleted
			}
			return err
		}
		var current model.Flow

		if project.GraphVersion != 0 {
			return ErrCanvasGraphRequired
		}
		if err := tx.Where("user_id = ? AND project_id = ?", strings.TrimSpace(userID), strings.TrimSpace(projectID)).First(&current).Error; err != nil {
			return err
		}
		if current.Revision != expectedRevision {
			return ErrFlowRevisionConflict
		}
		if canvasJSONEqual(current.Data, data) {
			saved = current
			return nil
		}
		newRevision := expectedRevision + 1
		result := tx.Model(&model.Flow{}).Where("id = ? AND user_id = ? AND project_id = ? AND revision = ?", current.ID, userID, projectID, expectedRevision).Updates(map[string]any{"data": data, "revision": newRevision, "updated_at": now})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrFlowRevisionConflict
		}
		if err := tx.Create(&model.FlowVersion{ID: newFlowRepositoryID("flow-version"), FlowID: current.ID, Revision: newRevision, Data: data, CreatedBy: userIDForVersion, ChangeType: "restore", CreatedAt: now}).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.CanvasProject{}).Where("user_id = ? AND id = ? AND deleted_at = ''", userID, projectID).Update("updated_at", now).Error; err != nil {
			return err
		}
		return tx.Where("id = ?", current.ID).First(&saved).Error
	})
	return saved, err
}

func newFlowRepositoryID(prefix string) string {
	return prefix + "-" + uuid.NewString()
}

func canvasJSONEqual(a, b string) bool {
	var left, right any
	l, r := json.NewDecoder(strings.NewReader(a)), json.NewDecoder(strings.NewReader(b))
	l.UseNumber()
	r.UseNumber()
	if l.Decode(&left) != nil || r.Decode(&right) != nil {
		return a == b
	}
	return reflect.DeepEqual(left, right)
}

// Existing IDs always retain their latest workspace, including retained layouts after deletion.
func seedCanvasNodeWorkspace(current, candidate, previousFlow, nextFlow string) (string, error) {
	workspace, incoming := map[string]json.RawMessage{}, map[string]json.RawMessage{}
	if current != "" && json.Unmarshal([]byte(current), &workspace) != nil {
		return "", errors.New("画布工作区数据无效")
	}
	if candidate != "" && json.Unmarshal([]byte(candidate), &incoming) != nil {
		return "", errors.New("画布工作区数据无效")
	}
	var before, after struct {
		Nodes []struct {
			ID string `json:"id"`
		} `json:"nodes"`
	}
	if json.Unmarshal([]byte(previousFlow), &before) != nil || json.Unmarshal([]byte(nextFlow), &after) != nil {
		return "", errors.New("画布节点数据无效")
	}
	existing := map[string]bool{}
	for _, node := range before.Nodes {
		existing[node.ID] = true
	}
	for _, key := range []string{"nodeLayouts", "nodeRuntime"} {
		stored, seeds := map[string]json.RawMessage{}, map[string]json.RawMessage{}
		if raw := workspace[key]; len(raw) > 0 && json.Unmarshal(raw, &stored) != nil {
			return "", errors.New("画布工作区节点数据无效")
		}
		if raw := incoming[key]; len(raw) > 0 && json.Unmarshal(raw, &seeds) != nil {
			return "", errors.New("画布工作区节点数据无效")
		}
		for _, node := range after.Nodes {
			if _, retained := stored[node.ID]; !existing[node.ID] && !retained {
				if seed, ok := seeds[node.ID]; ok {
					stored[node.ID] = seed
				}
			}
		}
		if len(stored) > 0 {
			workspace[key], _ = json.Marshal(stored)
		}
	}
	encoded, err := json.Marshal(workspace)
	return string(encoded), err
}

func ListLiveFlowsForStorageRefs() ([]model.Flow, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var flows []model.Flow
	err = db.Joins("JOIN canvas_projects ON canvas_projects.user_id = flows.user_id AND canvas_projects.id = flows.project_id").Where("canvas_projects.deleted_at = ''").Find(&flows).Error
	return flows, err
}

func DeleteUserCanvasFlowData(tx *gorm.DB, userID string, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	if err := tx.Where("user_id = ? AND project_id IN ?", userID, ids).Delete(&model.Flow{}).Error; err != nil {
		return err
	}
	return nil
}
