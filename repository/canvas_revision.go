package repository

import (
	"errors"

	"github.com/CrowWizard/canvas/model"
	"gorm.io/gorm"
)

type CanvasGraphRevision struct {
	Revision model.CanvasRevision
	Nodes    []model.CanvasRevisionNode
	Edges    []model.CanvasRevisionEdge
}

func ListCanvasGraphRevisions(scope CanvasGraphScope) ([]model.CanvasRevision, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	if _, err := canvasGraphProject(db, scope); err != nil {
		return nil, err
	}
	revisions := []model.CanvasRevision{}
	err = db.Where("user_id = ? AND project_id = ?", scope.UserID, scope.ProjectID).
		Order("revision DESC").Find(&revisions).Error
	return revisions, err
}

func GetCanvasGraphRevision(scope CanvasGraphScope, number int) (CanvasGraphRevision, error) {
	db, err := DB()
	if err != nil {
		return CanvasGraphRevision{}, err
	}
	if _, err := canvasGraphProject(db, scope); err != nil {
		return CanvasGraphRevision{}, err
	}
	return getCanvasGraphRevision(db, scope, number)
}

func getCanvasGraphRevision(db *gorm.DB, scope CanvasGraphScope, number int) (CanvasGraphRevision, error) {
	revision := CanvasGraphRevision{Nodes: []model.CanvasRevisionNode{}, Edges: []model.CanvasRevisionEdge{}}
	if err := db.Where("user_id = ? AND project_id = ? AND revision = ?", scope.UserID, scope.ProjectID, number).
		First(&revision.Revision).Error; err != nil {
		return revision, err
	}
	if err := db.Where("revision_id = ?", revision.Revision.ID).Order("ordinal, node_id").
		Find(&revision.Nodes).Error; err != nil {
		return revision, err
	}
	err := db.Where("revision_id = ?", revision.Revision.ID).Order("ordinal, edge_id").Find(&revision.Edges).Error
	return revision, err
}

func RestoreCanvasGraph(scope CanvasGraphScope, number int, change CanvasGraphChange) (CanvasGraph, error) {
	db, err := DB()
	if err != nil {
		return CanvasGraph{}, err
	}
	return restoreCanvasGraph(db, scope, number, change)
}

func restoreCanvasGraph(db *gorm.DB, scope CanvasGraphScope, number int,
	change CanvasGraphChange) (CanvasGraph, error) {
	var graph CanvasGraph
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := lockCanvasProject(tx, scope.UserID, scope.ProjectID); err != nil {
			return err
		}
		project, err := canvasGraphProject(tx, scope)
		if err != nil {
			return err
		}
		if project.ContentRevision != change.ExpectedRevision {
			return ErrFlowRevisionConflict
		}
		revision, err := getCanvasGraphRevision(tx, scope, number)
		if err != nil {
			return err
		}
		if err := addCanvasStorageRefs(tx, scope.UserID, model.StorageRefProject, scope.ProjectID,
			change.StorageObjectIDs); err != nil {
			return err
		}
		if err := restoreCanvasGraphRows(tx, scope, revision, change.Revision.CreatedAt); err != nil {
			return err
		}
		project.ContentRevision++
		project.RuntimeRevision++
		project.ConfigJSON, project.UpdatedAt = revision.Revision.ConfigJSON, change.Revision.CreatedAt
		if err := tx.Model(&model.CanvasProject{}).Where("user_id = ? AND id = ?", scope.UserID, scope.ProjectID).
			Updates(map[string]any{"content_revision": project.ContentRevision,
				"runtime_revision": project.RuntimeRevision, "config_json": project.ConfigJSON,
				"updated_at": project.UpdatedAt}).Error; err != nil {
			return err
		}
		if err := saveCanvasGraphRevision(tx, project, change.Revision); err != nil {
			return err
		}
		graph.Project = project
		return readCanvasGraph(tx, scope, &graph)
	})
	return graph, err
}

func restoreCanvasGraphRows(tx *gorm.DB, scope CanvasGraphScope, revision CanvasGraphRevision, at string) error {
	where := "user_id = ? AND project_id = ?"
	var live []model.CanvasNode
	if err := tx.Where(where+" AND deleted_at = ''", scope.UserID, scope.ProjectID).
		Find(&live).Error; err != nil {
		return err
	}
	pointers := map[string]string{}
	for _, node := range live {
		pointers[node.ID] = node.CurrentAttemptID
	}
	for _, entity := range []any{&model.CanvasNode{}, &model.CanvasEdge{}} {
		if err := tx.Model(entity).Where(where, scope.UserID, scope.ProjectID).
			Where("deleted_at = ''").Updates(map[string]any{"deleted_at": at, "updated_at": at}).Error; err != nil {
			return err
		}
	}
	for _, snapshot := range revision.Nodes {
		node := model.CanvasNode{UserID: scope.UserID, ProjectID: scope.ProjectID, ID: snapshot.NodeID,
			NodeType: snapshot.NodeType, Title: snapshot.Title, ContentJSON: snapshot.ContentJSON,
			PositionX: snapshot.PositionX, PositionY: snapshot.PositionY, Width: snapshot.Width,
			Height: snapshot.Height, LayoutJSON: snapshot.LayoutJSON, Ordinal: snapshot.Ordinal,
			CreatedAt: at, UpdatedAt: at, Revision: 1}
		var current model.CanvasNode
		err := tx.Where(where+" AND id = ?", scope.UserID, scope.ProjectID, node.ID).First(&current).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if err == nil {
			node.CreatedAt, node.Revision = current.CreatedAt, current.Revision+1
			// 只保留仍存活节点的当前任务；显式恢复墓碑节点不重新绑定旧任务。
			node.CurrentAttemptID = pointers[node.ID]
		}
		if err := tx.Save(&node).Error; err != nil {
			return err
		}
	}
	for _, snapshot := range revision.Edges {
		edge := model.CanvasEdge{UserID: scope.UserID, ProjectID: scope.ProjectID, ID: snapshot.EdgeID,
			FromNodeID: snapshot.FromNodeID, ToNodeID: snapshot.ToNodeID, EdgeType: snapshot.EdgeType,
			ConfigJSON: snapshot.ConfigJSON, Ordinal: snapshot.Ordinal, CreatedAt: at, UpdatedAt: at}
		var current model.CanvasEdge
		err := tx.Where(where+" AND id = ?", scope.UserID, scope.ProjectID, edge.ID).First(&current).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if err == nil {
			edge.CreatedAt = current.CreatedAt
		}
		if err := tx.Save(&edge).Error; err != nil {
			return err
		}
	}
	return nil
}
