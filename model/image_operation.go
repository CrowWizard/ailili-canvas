package model

import "encoding/json"

// ImageOperation freezes edit intent; CanvasImageTask remains the execution ledger.
type ImageOperation struct {
	ID            string                 `json:"id" gorm:"primaryKey"`
	UserID        string                 `json:"-" gorm:"index:idx_image_operations_user_project_created,priority:1"`
	ProjectID     string                 `json:"projectId" gorm:"index:idx_image_operations_user_project_created,priority:2"`
	FlowID        string                 `json:"flowId"`
	SourceNodeID  string                 `json:"sourceNodeId"`
	ResultNodeIDs []string               `json:"resultNodeIds" gorm:"serializer:json;type:text"`
	Kind          string                 `json:"kind"`
	Execution     string                 `json:"execution"`
	Spec          ImageOperationSpec     `json:"spec" gorm:"serializer:json;type:text"`
	TaskID        string                 `json:"taskId" gorm:"index"`
	Status        string                 `json:"status"`
	Results       []ImageOperationResult `json:"results" gorm:"serializer:json;type:text"`
	ErrorCode     string                 `json:"errorCode"`
	ErrorMessage  string                 `json:"errorMessage" gorm:"type:text"`
	RetryOfID     string                 `json:"retryOfId"`
	CreatedAt     string                 `json:"createdAt" gorm:"index:idx_image_operations_user_project_created,priority:3"`
	StartedAt     string                 `json:"startedAt"`
	CompletedAt   string                 `json:"completedAt"`
}
type ImageOperationAsset struct {
	StorageKey string `json:"storageKey"`
	MimeType   string `json:"mimeType"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
}
type ImageOperationInput struct {
	ImageOperationAsset
	Role string `json:"role"`
}
type ImageOperationSpec struct {
	Source       ImageOperationAsset   `json:"source"`
	SourceNodeID string                `json:"sourceNodeId"`
	FlowRevision int                   `json:"flowRevision"`
	Inputs       []ImageOperationInput `json:"inputs"`
	Parameters   json.RawMessage       `json:"parameters"`
	Model        string                `json:"model"`
	ChannelID    string                `json:"channelId"`
	Prompt       string                `json:"prompt"`
	Adapter      string                `json:"adapter"`
	Cells        []ImageOperationCell  `json:"cells,omitempty"`
}
type ImageOperationCell struct {
	CellIndex int `json:"cellIndex"`
	X         int `json:"x"`
	Y         int `json:"y"`
	Width     int `json:"width"`
	Height    int `json:"height"`
}
type ImageOperationResult struct {
	ImageOperationAsset
	URL       string `json:"url"`
	NodeID    string `json:"nodeId"`
	CellIndex *int   `json:"cellIndex,omitempty"`
}
type ImageOperationModel struct {
	Model     string   `json:"model"`
	Label     string   `json:"label"`
	Kinds     []string `json:"kinds"`
	MaxPixels int      `json:"maxPixels"`
	MaxEdge   int      `json:"maxEdge"`
}
type ImageOperationCamera struct {
	Azimuth   float64 `json:"azimuthDeg"`
	Elevation float64 `json:"elevationDeg"`
	FOV       float64 `json:"fovDeg"`
	Distance  float64 `json:"distance"`
	Prompt    string  `json:"prompt"`
}
type ImageOperationLight struct {
	Enabled   bool    `json:"enabled"`
	Azimuth   float64 `json:"azimuthDeg"`
	Elevation float64 `json:"elevationDeg"`
	Intensity float64 `json:"intensity"`
	Color     string  `json:"colorHex"`
}
type ImageOperationLighting struct {
	Main   ImageOperationLight `json:"main"`
	Fill   ImageOperationLight `json:"fill"`
	Prompt string              `json:"smartPrompt"`
}
type ImageOperationPoint struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}
type ImageOperationSelection struct {
	Kind   string                `json:"kind"`
	Start  *ImageOperationPoint  `json:"start,omitempty"`
	End    *ImageOperationPoint  `json:"end,omitempty"`
	Points []ImageOperationPoint `json:"points,omitempty"`
	Width  float64               `json:"width,omitempty"`
	Mode   string                `json:"mode,omitempty"`
}
type ImageOperationElement struct {
	Action      string                    `json:"action"`
	Selections  []ImageOperationSelection `json:"selections"`
	Label       string                    `json:"label"`
	Instruction string                    `json:"instruction"`
	Target      *ImageOperationPoint      `json:"moveTarget"`
}
type ImageOperationSplit struct {
	Horizontal []float64 `json:"horizontalLines"`
	Vertical   []float64 `json:"verticalLines"`
	Selected   []int     `json:"selectedCells"`
}
type ImageOperationGrid struct {
	PresetKey     string `json:"presetKey"`
	PresetVersion int    `json:"presetVersion"`
}
