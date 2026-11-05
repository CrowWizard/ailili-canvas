package repository

import (
	"testing"

	"github.com/CrowWizard/canvas/model"
)

func TestCanvasGraphBackfillDryRunReportRollbackAndRefusal(t *testing.T) {
	db, scope := canvasGraphTestDB(t)
	if err := db.Model(&model.CanvasProject{}).Where("user_id = ? AND id = ?", scope.UserID, scope.ProjectID).
		Update("graph_version", 0).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.Flow{}, &model.FlowVersion{}, &model.CanvasImageTask{},
		&model.CanvasAudioTask{}, &model.VideoTask{}); err != nil {
		t.Fatal(err)
	}
	flow := model.Flow{ID: "flow", UserID: scope.UserID, ProjectID: scope.ProjectID,
		Revision: 1, Data: `{"nodes":[],"connections":[]}`}
	if err := db.Create(&flow).Error; err != nil {
		t.Fatal(err)
	}
	prepare := func(source CanvasBackfillSource) (CanvasBackfillData, []CanvasBackfillIssue) {
		return CanvasBackfillData{Nodes: []model.CanvasNode{{UserID: scope.UserID, ProjectID: scope.ProjectID,
			ID: "a", ContentJSON: "{}", LayoutJSON: "{}"}}, View: model.CanvasProjectView{
			UserID: scope.UserID, ProjectID: scope.ProjectID, Revision: 1}}, nil
	}
	report, err := backfillCanvasGraph(db, scope, true, prepare)
	if err != nil || report.Applied || report.Nodes != 1 {
		t.Fatal(report, err)
	}
	var count int64
	if err := db.Model(&model.CanvasNode{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatal(count, err)
	}
	report, err = backfillCanvasGraph(db, scope, false, func(s CanvasBackfillSource) (CanvasBackfillData, []CanvasBackfillIssue) {
		data, _ := prepare(s)
		return data, []CanvasBackfillIssue{{Resource: "task", ID: "unlinked", Reason: "missing node"}}
	})
	if err != nil || report.Applied || len(report.Issues) != 1 {
		t.Fatal(report, err)
	}
	if err := db.Model(&model.CanvasNode{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatal(count, err)
	}
	report, err = backfillCanvasGraph(db, scope, false, func(s CanvasBackfillSource) (CanvasBackfillData, []CanvasBackfillIssue) {
		data, _ := prepare(s)
		data.Nodes = append(data.Nodes, data.Nodes[0])
		return data, nil
	})
	if err == nil || report.Applied {
		t.Fatal("partial transaction accepted", report, err)
	}
	if err := db.Model(&model.CanvasNode{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatal(count, err)
	}
	report, err = backfillCanvasGraph(db, scope, false, prepare)
	if err != nil || !report.Applied {
		t.Fatal(report, err)
	}
	if _, err := backfillCanvasGraph(db, scope, false, prepare); err == nil {
		t.Fatal("existing graph overwritten")
	}
}

func TestCanvasGraphViewCASDoesNotChangeContent(t *testing.T) {
	db, scope := canvasGraphTestDB(t)
	if _, err := applyCanvasGraph(db, scope, graphTestChange(0, "a")); err != nil {
		t.Fatal(err)
	}
	view := model.CanvasProjectView{ViewportJSON: `{"x":1,"y":2,"k":1}`, UpdatedAt: "updated"}
	if err := saveCanvasGraphView(db, scope, view, 0); err != nil {
		t.Fatal(err)
	}
	if err := saveCanvasGraphView(db, scope, view, 0); err != ErrFlowRevisionConflict {
		t.Fatal(err)
	}
	graph, err := applyCanvasGraph(db, scope, graphTestChange(1))
	if err != nil || graph.Project.ContentRevision != 1 || graph.Project.ViewRevision != 1 {
		t.Fatal(graph, err)
	}
	var count int64
	if err := db.Model(&model.CanvasRevision{}).Count(&count).Error; err != nil || count != 1 {
		t.Fatal(count, err)
	}
}
