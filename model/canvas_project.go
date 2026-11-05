package model

type CanvasProject struct {
	UserID            string `json:"userId" gorm:"primaryKey;index:idx_canvas_projects_user_deleted_updated,priority:1"`
	ID                string `json:"id" gorm:"primaryKey"`
	Title             string `json:"title"`
	GraphVersion      int    `json:"graphVersion" gorm:"not null;default:0"`
	ContentRevision   int    `json:"contentRevision" gorm:"not null;default:0"`
	ViewRevision      int    `json:"viewRevision" gorm:"not null;default:0"`
	RuntimeRevision   int    `json:"runtimeRevision" gorm:"not null;default:0"`
	ConfigJSON        string `json:"-" gorm:"type:text"`
	WorkspaceData     string `json:"workspaceData" gorm:"type:text"`
	MetadataData      string `json:"-" gorm:"type:text"`
	MetadataRevision  int    `json:"metadataRevision" gorm:"not null;default:0"`
	WorkspaceRevision int    `json:"workspaceRevision" gorm:"not null;default:0"`
	CreatedAt         string `json:"createdAt"`
	UpdatedAt         string `json:"updatedAt" gorm:"index:idx_canvas_projects_user_deleted_updated,priority:3"`
	DeletedAt         string `json:"deletedAt" gorm:"not null;default:'';index:idx_canvas_projects_deleted_at;index:idx_canvas_projects_user_deleted_updated,priority:2"`
}

type CanvasProjectRevision struct {
	ID                string `json:"id"`
	RuntimeRevision   int    `json:"runtimeRevision"`
	FlowRevision      int    `json:"flowRevision"`
	MetadataRevision  int    `json:"metadataRevision"`
	WorkspaceRevision int    `json:"workspaceRevision"`
}

type Flow struct {
	ID        string `json:"id" gorm:"primaryKey"`
	UserID    string `json:"userId" gorm:"index;uniqueIndex:idx_flows_user_project,priority:1"`
	ProjectID string `json:"projectId" gorm:"index;uniqueIndex:idx_flows_user_project,priority:2"`
	Name      string `json:"name"`
	Data      string `json:"data" gorm:"type:text"`
	Revision  int    `json:"revision"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

type FlowVersion struct {
	ID         string `json:"id" gorm:"primaryKey"`
	FlowID     string `json:"flowId" gorm:"index;uniqueIndex:idx_flow_versions_flow_revision,priority:1"`
	Revision   int    `json:"revision" gorm:"uniqueIndex:idx_flow_versions_flow_revision,priority:2"`
	Data       string `json:"data" gorm:"type:text"`
	CreatedBy  string `json:"createdBy" gorm:"index"`
	ChangeType string `json:"changeType"`
	CreatedAt  string `json:"createdAt"`
}
