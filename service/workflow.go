package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
	"github.com/google/uuid"
)

type CreativeWorkflowPayload struct {
	ID          string          `json:"id"`
	OwnerUserID string          `json:"ownerUserId,omitempty"`
	Scope       string          `json:"scope"`
	Name        string          `json:"name"`
	Category    string          `json:"category"`
	Description string          `json:"description"`
	Data        json.RawMessage `json:"data"`
	CreatedAt   string          `json:"createdAt"`
	UpdatedAt   string          `json:"updatedAt"`
	LastRunAt   string          `json:"lastRunAt,omitempty"`
	Editable    bool            `json:"editable"`
}

type WorkflowAgentDraftRequest struct {
	Prompt      string   `json:"prompt"`
	Scope       string   `json:"scope"`
	Model       string   `json:"model"`
	ChannelID   string   `json:"channelId"`
	ChannelMode string   `json:"channelMode"`
	Protocol    string   `json:"protocol"`
	BaseURL     string   `json:"baseUrl"`
	APIKey      string   `json:"apiKey"`
	References  []string `json:"references"`
	GenerationID string `json:"generationId,omitempty"`
	CheckpointID string `json:"checkpointId,omitempty"`
}

type WorkflowAgentDraftResponse struct {
	Draft    any      `json:"draft"`
	Warnings []string `json:"warnings"`
	Model    string   `json:"model"`
}

func ListCreativeWorkflows(ctx context.Context) ([]CreativeWorkflowPayload, error) {
	user, ok := UserFromContext(ctx)
	if !ok || user.ID == "" {
		return nil, errors.New("请先登录")
	}
	records, err := repository.ListCreativeWorkflows(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	result := make([]CreativeWorkflowPayload, 0, len(records))
	for _, record := range records {
		result = append(result, creativeWorkflowPayload(record, user.ID))
	}
	return result, nil
}

func SaveCreativeWorkflow(ctx context.Context, payload CreativeWorkflowPayload) (CreativeWorkflowPayload, error) {
	user, ok := UserFromContext(ctx)
	if !ok || user.ID == "" {
		return CreativeWorkflowPayload{}, errors.New("请先登录")
	}
	var saved CreativeWorkflowPayload
	err := repository.UpdateBusinessResource(ctx, user.ID, "workflows", func(ctx context.Context) error {
		var err error
		saved, err = saveCreativeWorkflow(ctx, user.ID, payload)
		return err
	})
	return saved, err
}

func saveCreativeWorkflow(ctx context.Context, userID string, payload CreativeWorkflowPayload) (CreativeWorkflowPayload, error) {
	scope := strings.ToLower(strings.TrimSpace(payload.Scope))
	if scope != "public" {
		scope = "private"
	}
	current := now()
	id := strings.TrimSpace(payload.ID)
	var existing model.CreativeWorkflow
	if id != "" {
		record, found, err := repository.GetCreativeWorkflow(ctx, id)
		if err != nil {
			return CreativeWorkflowPayload{}, err
		}
		if found {
			if record.OwnerUserID != userID {
				return CreativeWorkflowPayload{}, errors.New("只能编辑自己的工作流")
			}
			if record.DeletedAt.Valid {
				return CreativeWorkflowPayload{}, repository.BusinessRevisionConflict(ctx, true)
			}
			existing = record
		}
	}
	if id == "" {
		id = uuid.NewString()
	}
	createdAt := existing.CreatedAt
	if createdAt == "" {
		createdAt = current
	}
	record := model.CreativeWorkflow{
		ID:          id,
		OwnerUserID: userID,
		Scope:       scope,
		Name:        strings.TrimSpace(payload.Name),
		Category:    strings.TrimSpace(payload.Category),
		Description: strings.TrimSpace(payload.Description),
		Data:        string(payload.Data),
		CreatedAt:   createdAt,
		UpdatedAt:   current,
		LastRunAt:   payload.LastRunAt,
	}
	if record.Name == "" {
		return CreativeWorkflowPayload{}, errors.New("请输入工作流名称")
	}
	if strings.TrimSpace(record.Data) == "" {
		record.Data = "{}"
	}
	saved, err := repository.SaveCreativeWorkflow(ctx, record)
	if err != nil {
		return CreativeWorkflowPayload{}, err
	}
	return creativeWorkflowPayload(saved, userID), nil
}

func DeleteCreativeWorkflow(ctx context.Context, id string) error {
	user, ok := UserFromContext(ctx)
	if !ok || user.ID == "" {
		return errors.New("请先登录")
	}
	return repository.UpdateBusinessResource(ctx, user.ID, "workflows", func(ctx context.Context) error {
		record, found, err := repository.GetCreativeWorkflow(ctx, id)
		if err != nil {
			return err
		}
		if !found {
			return nil
		}
		if record.OwnerUserID != user.ID {
			return errors.New("只能删除自己的工作流")
		}
		if record.DeletedAt.Valid {
			return repository.BusinessRevisionConflict(ctx, true)
		}
		return repository.DeleteCreativeWorkflow(ctx, id)
	})
}

func creativeWorkflowPayload(record model.CreativeWorkflow, currentUserID string) CreativeWorkflowPayload {
	data := json.RawMessage(record.Data)
	if len(data) == 0 {
		data = json.RawMessage(`{}`)
	}
	return CreativeWorkflowPayload{
		ID:          record.ID,
		OwnerUserID: record.OwnerUserID,
		Scope:       record.Scope,
		Name:        record.Name,
		Category:    record.Category,
		Description: record.Description,
		Data:        data,
		CreatedAt:   record.CreatedAt,
		UpdatedAt:   record.UpdatedAt,
		LastRunAt:   record.LastRunAt,
		Editable:    record.OwnerUserID == currentUserID,
	}
}
