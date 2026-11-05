package repository

import (
	"errors"

	"github.com/CrowWizard/canvas/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// 回填是显式停写操作，不在启动迁移或项目读取时自动运行。
type CanvasBackfillSource struct {
	Project  model.CanvasProject
	Flow     model.Flow
	Versions []model.FlowVersion
	Images   []model.CanvasImageTask
	Audios   []model.CanvasAudioTask
	Videos   []model.VideoTask
	Objects  []model.StorageObject
}

type CanvasBackfillData struct {
	Nodes      []model.CanvasNode
	Edges      []model.CanvasEdge
	View       model.CanvasProjectView
	Attempts   []model.CanvasGenerationAttempt
	Outputs    []model.CanvasGenerationOutput
	Revisions  []CanvasGraphRevision
	Refs       []model.StorageObjectRef
	ConfigJSON string
}

type CanvasBackfillIssue struct {
	Resource string `json:"resource"`
	ID       string `json:"id"`
	Reason   string `json:"reason"`
}

type CanvasBackfillReport struct {
	ProjectID string                `json:"projectId"`
	DryRun    bool                  `json:"dryRun"`
	Applied   bool                  `json:"applied"`
	Nodes     int                   `json:"nodes"`
	Edges     int                   `json:"edges"`
	Attempts  int                   `json:"attempts"`
	Outputs   int                   `json:"outputs"`
	Revisions int                   `json:"revisions"`
	Issues    []CanvasBackfillIssue `json:"issues"`
}

type CanvasBackfillPrepare func(CanvasBackfillSource) (CanvasBackfillData, []CanvasBackfillIssue)

func BackfillCanvasGraph(db *gorm.DB, scope CanvasGraphScope, dryRun bool,
	prepare CanvasBackfillPrepare) (CanvasBackfillReport, error) {
	if db == nil {
		return CanvasBackfillReport{}, errors.New("回填必须显式提供数据库连接")
	}
	return backfillCanvasGraph(db, scope, dryRun, prepare)
}

func backfillCanvasGraph(db *gorm.DB, scope CanvasGraphScope, dryRun bool,
	prepare CanvasBackfillPrepare) (CanvasBackfillReport, error) {
	report := CanvasBackfillReport{ProjectID: scope.ProjectID, DryRun: dryRun, Issues: []CanvasBackfillIssue{}}
	if prepare == nil {
		return report, errors.New("回填转换器不能为空")
	}
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := lockCanvasProject(tx, scope.UserID, scope.ProjectID); err != nil {
			return err
		}
		source, err := readCanvasBackfillSource(tx, scope)
		if err != nil {
			return err
		}
		if err := canvasBackfillDestinationEmpty(tx, scope, source.Project); err != nil {
			return err
		}
		data, issues := prepare(source)
		report.Nodes, report.Edges = len(data.Nodes), len(data.Edges)
		report.Attempts, report.Outputs, report.Revisions = len(data.Attempts), len(data.Outputs), len(data.Revisions)
		report.Issues = append(report.Issues, issues...)
		if dryRun || len(issues) > 0 {
			return nil
		}
		if err := writeCanvasBackfill(tx, source, data); err != nil {
			return err
		}
		report.Applied = true
		return nil
	})
	if err != nil {
		report.Applied = false
	}
	return report, err
}

func readCanvasBackfillSource(tx *gorm.DB, scope CanvasGraphScope) (CanvasBackfillSource, error) {
	var source CanvasBackfillSource
	var err error
	source.Project, err = canvasProjectRoot(tx, scope)
	if err != nil {
		return source, err
	}
	if err := tx.Where("user_id = ? AND project_id = ?", scope.UserID, scope.ProjectID).
		First(&source.Flow).Error; err != nil {
		return source, err
	}
	if err := tx.Where("flow_id = ?", source.Flow.ID).Order("revision").Find(&source.Versions).Error; err != nil {
		return source, err
	}
	tasks := []any{&source.Images, &source.Audios, &source.Videos}
	for _, dest := range tasks {
		if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).
			Where("user_id = ? AND source_id = ? AND source = 'canvas'", scope.UserID, scope.ProjectID).
			Order("created_at, id").Find(dest).Error; err != nil {
			return source, err
		}
	}
	err = tx.Clauses(clause.Locking{Strength: "SHARE"}).
		Where("created_by = ? AND deleted_at = ''", scope.UserID).Find(&source.Objects).Error
	return source, err
}

func canvasBackfillDestinationEmpty(tx *gorm.DB, scope CanvasGraphScope, project model.CanvasProject) error {
	if project.GraphVersion != 0 || project.ContentRevision != 0 || project.ViewRevision != 0 {
		return errors.New("关系画布已存在，禁止覆盖回填")
	}
	for _, entity := range []any{&model.CanvasNode{}, &model.CanvasEdge{}, &model.CanvasProjectView{},
		&model.CanvasGenerationAttempt{}, &model.CanvasRevision{}} {
		var count int64
		if err := tx.Model(entity).Where("user_id = ? AND project_id = ?", scope.UserID, scope.ProjectID).
			Count(&count).Error; err != nil {
			return err
		}
		if count != 0 {
			return errors.New("关系画布目标非空，禁止覆盖回填")
		}
	}
	return nil
}

func writeCanvasBackfill(tx *gorm.DB, source CanvasBackfillSource, data CanvasBackfillData) error {
	for _, node := range data.Nodes {
		if err := tx.Create(&node).Error; err != nil {
			return err
		}
	}
	for _, edge := range data.Edges {
		if err := tx.Create(&edge).Error; err != nil {
			return err
		}
	}
	if err := tx.Create(&data.View).Error; err != nil {
		return err
	}
	for _, attempt := range data.Attempts {
		if err := tx.Create(&attempt).Error; err != nil {
			return err
		}
	}
	for _, output := range data.Outputs {
		if err := tx.Create(&output).Error; err != nil {
			return err
		}
	}
	for _, revision := range data.Revisions {
		if err := tx.Create(&revision.Revision).Error; err != nil {
			return err
		}
		for _, node := range revision.Nodes {
			if err := tx.Create(&node).Error; err != nil {
				return err
			}
		}
		for _, edge := range revision.Edges {
			if err := tx.Create(&edge).Error; err != nil {
				return err
			}
		}
	}
	if len(data.Refs) > 0 {
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(data.Refs, 200).Error; err != nil {
			return err
		}
	}
	return tx.Model(&model.CanvasProject{}).Where("user_id = ? AND id = ?", source.Project.UserID, source.Project.ID).
		Updates(map[string]any{"graph_version": 1, "content_revision": source.Flow.Revision, "view_revision": data.View.Revision,
			"config_json": data.ConfigJSON}).Error
}
