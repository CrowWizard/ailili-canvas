package repository

import (
	"database/sql"
	"errors"

	"github.com/CrowWizard/canvas/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// CanvasGraphScope 将账号范围与项目范围绑定，禁止仅凭节点 ID 查询。
type CanvasGraphScope struct{ UserID, ProjectID string }

type CanvasGraph struct {
	Project  model.CanvasProject             `json:"project"`
	Nodes    []model.CanvasNode              `json:"nodes"`
	Edges    []model.CanvasEdge              `json:"edges"`
	View     model.CanvasProjectView         `json:"view"`
	Attempts []model.CanvasGenerationAttempt `json:"attempts"`
	Outputs  []model.CanvasGenerationOutput  `json:"outputs"`
}

type CanvasGraphChange struct {
	Nodes            []model.CanvasNode       `json:"nodes"`
	Edges            []model.CanvasEdge       `json:"edges"`
	DeleteNodeIDs    []string                 `json:"deleteNodeIds"`
	DeleteEdgeIDs    []string                 `json:"deleteEdgeIds"`
	ConfigJSON       *string                  `json:"configJson"`
	ExpectedRevision int                      `json:"expectedRevision"`
	Revision         model.CanvasRevision     `json:"revision"`
	StorageObjectIDs []string                 `json:"-"`
	InitialView      *model.CanvasProjectView `json:"-"`
}

var ErrCanvasGraphRequired = errors.New("此项目已使用关系画布，请使用节点和连线接口")
var ErrCanvasGraphNotReady = errors.New("此项目尚未完成关系画布回填，不能混用新旧接口")

func canvasProjectRoot(tx *gorm.DB, scope CanvasGraphScope) (model.CanvasProject, error) {
	var project model.CanvasProject
	if scope.UserID == "" || scope.ProjectID == "" {
		return project, errors.New("画布归属不能为空")
	}
	err := tx.Where("user_id = ? AND id = ? AND deleted_at = ''", scope.UserID, scope.ProjectID).
		First(&project).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = ErrCanvasProjectDeleted
	}
	return project, err
}

func canvasGraphProject(tx *gorm.DB, scope CanvasGraphScope) (model.CanvasProject, error) {
	project, err := canvasProjectRoot(tx, scope)
	if err == nil && project.GraphVersion != 1 {
		err = ErrCanvasGraphNotReady
	}
	return project, err
}

func GetCanvasGraph(scope CanvasGraphScope) (CanvasGraph, error) {
	db, err := DB()
	if err != nil {
		return CanvasGraph{}, err
	}
	return getCanvasGraph(db, scope)
}

func getCanvasGraph(db *gorm.DB, scope CanvasGraphScope) (CanvasGraph, error) {
	var graph CanvasGraph
	err := db.Transaction(func(tx *gorm.DB) error {
		var err error
		graph.Project, err = canvasGraphProject(tx, scope)
		if err != nil {
			return err
		}
		return readCanvasGraph(tx, scope, &graph)
	}, canvasGraphReadOptions())
	return graph, err
}

func canvasGraphReadOptions() *sql.TxOptions {
	return &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true}
}

func readCanvasGraph(tx *gorm.DB, scope CanvasGraphScope, graph *CanvasGraph) error {
	graph.Nodes, graph.Edges = []model.CanvasNode{}, []model.CanvasEdge{}
	graph.Attempts, graph.Outputs = []model.CanvasGenerationAttempt{}, []model.CanvasGenerationOutput{}
	where, args := "user_id = ? AND project_id = ? AND deleted_at = ''", []any{scope.UserID, scope.ProjectID}
	if err := tx.Where(where, args...).Order("ordinal, id").Find(&graph.Nodes).Error; err != nil {
		return err
	}
	if err := tx.Where(where, args...).Order("ordinal, id").Find(&graph.Edges).Error; err != nil {
		return err
	}
	err := tx.Where("user_id = ? AND project_id = ?", scope.UserID, scope.ProjectID).First(&graph.View).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	ids := []string{}
	for _, node := range graph.Nodes {
		if node.CurrentAttemptID != "" {
			ids = append(ids, node.CurrentAttemptID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	if err := tx.Where("user_id = ? AND project_id = ? AND id IN ?", scope.UserID, scope.ProjectID, ids).
		Find(&graph.Attempts).Error; err != nil {
		return err
	}
	return tx.Where("attempt_id IN (?)", tx.Model(&model.CanvasGenerationAttempt{}).Select("id").
		Where("user_id = ? AND project_id = ? AND id IN ?", scope.UserID, scope.ProjectID, ids)).
		Order("role, ordinal").Find(&graph.Outputs).Error
}

func ApplyCanvasGraph(scope CanvasGraphScope, change CanvasGraphChange) (CanvasGraph, error) {
	db, err := DB()
	if err != nil {
		return CanvasGraph{}, err
	}
	return applyCanvasGraph(db, scope, change)
}

func applyCanvasGraph(db *gorm.DB, scope CanvasGraphScope, change CanvasGraphChange) (CanvasGraph, error) {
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
		if len(change.Nodes)+len(change.Edges)+len(change.DeleteNodeIDs)+len(change.DeleteEdgeIDs) == 0 &&
			(change.ConfigJSON == nil || canvasJSONEqual(project.ConfigJSON, *change.ConfigJSON)) {
			graph.Project = project
			return readCanvasGraph(tx, scope, &graph)
		}
		if err := writeCanvasGraphRows(tx, scope, change); err != nil {
			return err
		}
		if err := addCanvasStorageRefs(tx, scope.UserID, model.StorageRefProject, scope.ProjectID,
			change.StorageObjectIDs); err != nil {
			return err
		}
		project.ContentRevision++
		project.UpdatedAt = change.Revision.CreatedAt
		if change.ConfigJSON != nil {
			project.ConfigJSON = *change.ConfigJSON
		}
		result := tx.Model(&model.CanvasProject{}).
			Where("user_id = ? AND id = ? AND content_revision = ? AND deleted_at = ''",
				scope.UserID, scope.ProjectID, change.ExpectedRevision).
			Updates(map[string]any{"content_revision": project.ContentRevision,
				"config_json": project.ConfigJSON, "updated_at": project.UpdatedAt})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrFlowRevisionConflict
		}
		if err := saveCanvasGraphRevision(tx, project, change.Revision); err != nil {
			return err
		}
		graph.Project = project
		return readCanvasGraph(tx, scope, &graph)
	})
	return graph, err
}

func writeCanvasGraphRows(tx *gorm.DB, scope CanvasGraphScope, change CanvasGraphChange) error {
	now := change.Revision.CreatedAt
	where := "user_id = ? AND project_id = ?"
	if len(change.DeleteNodeIDs) > 0 {
		if err := tx.Model(&model.CanvasNode{}).Where(where, scope.UserID, scope.ProjectID).
			Where("id IN ? AND deleted_at = ''", change.DeleteNodeIDs).
			Updates(map[string]any{"deleted_at": now, "updated_at": now}).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.CanvasEdge{}).Where(where, scope.UserID, scope.ProjectID).
			Where("from_node_id IN ? OR to_node_id IN ?", change.DeleteNodeIDs, change.DeleteNodeIDs).
			Updates(map[string]any{"deleted_at": now, "updated_at": now}).Error; err != nil {
			return err
		}
	}
	if len(change.DeleteEdgeIDs) > 0 {
		if err := tx.Model(&model.CanvasEdge{}).Where(where, scope.UserID, scope.ProjectID).
			Where("id IN ?", change.DeleteEdgeIDs).
			Updates(map[string]any{"deleted_at": now, "updated_at": now}).Error; err != nil {
			return err
		}
	}
	for _, node := range change.Nodes {
		if err := writeCanvasNode(tx, scope, node); err != nil {
			return err
		}
	}
	for _, edge := range change.Edges {
		if err := writeCanvasEdge(tx, scope, edge); err != nil {
			return err
		}
	}
	return nil
}

func writeCanvasNode(tx *gorm.DB, scope CanvasGraphScope, node model.CanvasNode) error {
	if node.ID == "" || node.CurrentAttemptID != "" || node.DeletedAt != "" {
		return errors.New("节点 ID 无效或包含服务端状态")
	}
	var current model.CanvasNode
	err := tx.Where("user_id = ? AND project_id = ? AND id = ?", scope.UserID, scope.ProjectID, node.ID).
		First(&current).Error
	node.UserID, node.ProjectID = scope.UserID, scope.ProjectID
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return tx.Create(&node).Error
	}
	if err != nil {
		return err
	}
	if current.DeletedAt != "" {
		return errors.New("已删除节点不能复用原 ID")
	}
	node.CreatedAt, node.CurrentAttemptID = current.CreatedAt, current.CurrentAttemptID
	node.Revision = current.Revision + 1
	return tx.Model(&model.CanvasNode{}).
		Where("user_id = ? AND project_id = ? AND id = ? AND deleted_at = ''", scope.UserID, scope.ProjectID, node.ID).
		Select("node_type", "title", "content_json", "position_x", "position_y", "width", "height",
			"layout_json", "ordinal", "revision", "updated_at").Updates(&node).Error
}

func writeCanvasEdge(tx *gorm.DB, scope CanvasGraphScope, edge model.CanvasEdge) error {
	if edge.ID == "" || edge.FromNodeID == "" || edge.ToNodeID == "" ||
		edge.FromNodeID == edge.ToNodeID || edge.DeletedAt != "" {
		return errors.New("连线 ID 或端点无效")
	}
	var count int64
	ids := uniqueTrimmedValues(edge.FromNodeID, edge.ToNodeID)
	if err := tx.Model(&model.CanvasNode{}).
		Where("user_id = ? AND project_id = ? AND id IN ? AND deleted_at = ''", scope.UserID, scope.ProjectID, ids).
		Count(&count).Error; err != nil {
		return err
	}
	if count != int64(len(ids)) {
		return errors.New("连线端点不存在或已删除")
	}
	var current model.CanvasEdge
	err := tx.Where("user_id = ? AND project_id = ? AND id = ?", scope.UserID, scope.ProjectID, edge.ID).
		First(&current).Error
	edge.UserID, edge.ProjectID = scope.UserID, scope.ProjectID
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return tx.Create(&edge).Error
	}
	if err != nil {
		return err
	}
	if current.DeletedAt != "" {
		return errors.New("已删除连线不能复用原 ID")
	}
	return tx.Model(&model.CanvasEdge{}).
		Where("user_id = ? AND project_id = ? AND id = ?", scope.UserID, scope.ProjectID, edge.ID).
		Select("from_node_id", "to_node_id", "edge_type", "config_json", "ordinal", "updated_at").Updates(&edge).Error
}

func saveCanvasGraphRevision(tx *gorm.DB, project model.CanvasProject, revision model.CanvasRevision) error {
	revision.UserID, revision.ProjectID = project.UserID, project.ID
	revision.Revision, revision.ConfigJSON = project.ContentRevision, project.ConfigJSON
	if err := tx.Create(&revision).Error; err != nil {
		return err
	}
	var nodes []model.CanvasNode
	var edges []model.CanvasEdge
	where := "user_id = ? AND project_id = ? AND deleted_at = ''"
	if err := tx.Where(where, project.UserID, project.ID).Find(&nodes).Error; err != nil {
		return err
	}
	if err := tx.Where(where, project.UserID, project.ID).Find(&edges).Error; err != nil {
		return err
	}
	for _, node := range nodes {
		snapshot := model.CanvasRevisionNode{RevisionID: revision.ID, NodeID: node.ID, NodeType: node.NodeType,
			Title: node.Title, ContentJSON: node.ContentJSON, PositionX: node.PositionX, PositionY: node.PositionY,
			Width: node.Width, Height: node.Height, LayoutJSON: node.LayoutJSON, Ordinal: node.Ordinal}
		if err := tx.Create(&snapshot).Error; err != nil {
			return err
		}
	}
	for _, edge := range edges {
		snapshot := model.CanvasRevisionEdge{RevisionID: revision.ID, EdgeID: edge.ID, FromNodeID: edge.FromNodeID,
			ToNodeID: edge.ToNodeID, EdgeType: edge.EdgeType, ConfigJSON: edge.ConfigJSON, Ordinal: edge.Ordinal}
		if err := tx.Create(&snapshot).Error; err != nil {
			return err
		}
	}
	return nil
}

func SaveCanvasGraphView(scope CanvasGraphScope, view model.CanvasProjectView, expected int) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return saveCanvasGraphView(db, scope, view, expected)
}

func saveCanvasGraphView(db *gorm.DB, scope CanvasGraphScope, view model.CanvasProjectView, expected int) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if err := lockCanvasProject(tx, scope.UserID, scope.ProjectID); err != nil {
			return err
		}
		project, err := canvasGraphProject(tx, scope)
		if err != nil {
			return err
		}
		if project.ViewRevision != expected {
			return ErrFlowRevisionConflict
		}
		if err := addCanvasStorageRefs(tx, scope.UserID, model.StorageRefProject, scope.ProjectID,
			view.StorageObjectIDs); err != nil {
			return err
		}
		view.UserID, view.ProjectID, view.Revision = scope.UserID, scope.ProjectID, expected+1
		if err := tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&view).Error; err != nil {
			return err
		}
		return tx.Model(&model.CanvasProject{}).Where("user_id = ? AND id = ?", scope.UserID, scope.ProjectID).
			Update("view_revision", view.Revision).Error
	})
}
