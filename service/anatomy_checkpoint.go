package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
	"github.com/google/uuid"
)

type AnatomyCheckpointView struct {
	ID        string `json:"id"`
	Status    string `json:"status"`
	Round     int    `json:"round"`
	LastError string `json:"lastError,omitempty"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

func anatomyCheckpointView(x model.AnatomyGenerationCheckpoint) AnatomyCheckpointView {
	return AnatomyCheckpointView{ID: x.ID, Status: x.Status, Round: x.Round, LastError: x.LastError, CreatedAt: x.CreatedAt, UpdatedAt: x.UpdatedAt}
}

func GetAnatomyCheckpoint(ctx context.Context, id string) (AnatomyCheckpointView, error) {
	uid, err := anatomyUser(ctx)
	if err != nil {
		return AnatomyCheckpointView{}, err
	}
	x, err := repository.GetAnatomyGenerationCheckpoint(uid, strings.TrimSpace(id))
	if err != nil {
		return AnatomyCheckpointView{}, errors.New("断点不存在")
	}
	return anatomyCheckpointView(x), nil
}

func saveAnatomyCheckpoint(ctx context.Context, id string, request AnatomyGenerationRequest, state *anatomyMakerState, history string, round int, status, lastError string) string {
	user, ok := UserFromContext(ctx)
	if !ok || user.ID == "" {
		return id
	}
	if id == "" {
		id = uuid.NewString()
	}
	request.CurrentArtifact = nil
	request.CheckpointID = id
	req, _ := json.Marshal(request)
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_ = repository.SaveAnatomyGenerationCheckpoint(model.AnatomyGenerationCheckpoint{ID: id, UserID: user.ID, Request: string(req), State: anatomyCheckpointStateJSON(state), Conversation: history, History: history, Round: round, Status: status, LastError: lastError, CreatedAt: now, UpdatedAt: now})
	return id
}

func loadAnatomyCheckpoint(ctx context.Context, id string) (AnatomyGenerationRequest, *anatomyMakerState, string, error) {
	uid, err := anatomyUser(ctx)
	if err != nil {
		return AnatomyGenerationRequest{}, nil, "", err
	}
	x, err := repository.GetAnatomyGenerationCheckpoint(uid, strings.TrimSpace(id))
	if err != nil {
		return AnatomyGenerationRequest{}, nil, "", errors.New("断点不存在")
	}
	var request AnatomyGenerationRequest
	if json.Unmarshal([]byte(x.Request), &request) != nil {
		return request, nil, "", errors.New("断点请求无效")
	}
	state, err := anatomyStateFromCheckpoint(x.State)
	if err != nil {
		return request, nil, "", err
	}
	if x.Status == "completed" {
		return request, state, x.History, errors.New("断点已完成")
	}
	return request, state, x.History, nil
}
