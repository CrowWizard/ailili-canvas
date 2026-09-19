package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/tigerowo/infinite-canvas/model"
	"github.com/tigerowo/infinite-canvas/repository"
)

type canvasProjectMetadata struct {
	ID        string `json:"id"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

func canvasProjectFromRaw(
	userID string,
	raw json.RawMessage,
) (model.CanvasProject, error) {
	var metadata canvasProjectMetadata
	if len(raw) == 0 || json.Unmarshal(raw, &metadata) != nil {
		return model.CanvasProject{}, errors.New("画布项目数据无效")
	}

	metadata.ID = strings.TrimSpace(metadata.ID)
	metadata.CreatedAt = strings.TrimSpace(metadata.CreatedAt)
	metadata.UpdatedAt = strings.TrimSpace(metadata.UpdatedAt)
	if metadata.ID == "" || metadata.CreatedAt == "" ||
		metadata.UpdatedAt == "" {
		return model.CanvasProject{}, errors.New("画布项目数据无效")
	}

	return model.CanvasProject{
		UserID:      strings.TrimSpace(userID),
		ID:          metadata.ID,
		ProjectData: string(raw),
		CreatedAt:   metadata.CreatedAt,
		UpdatedAt:   metadata.UpdatedAt,
	}, nil
}

func canvasProjectData(
	projects []model.CanvasProject,
) []json.RawMessage {
	result := make([]json.RawMessage, 0, len(projects))
	for _, project := range projects {
		if strings.TrimSpace(project.ProjectData) != "" {
			result = append(
				result,
				json.RawMessage(project.ProjectData),
			)
		}
	}
	return result
}

func CurrentUserCanvasProjects(
	ctx context.Context,
) ([]json.RawMessage, error) {
	user, ok := UserFromContext(ctx)
	if !ok || user.ID == "" {
		return nil, errors.New("请先登录")
	}

	projects, err := repository.ListUserCanvasProjects(user.ID)
	if err != nil {
		return nil, err
	}
	return canvasProjectData(projects), nil
}

func SaveCurrentUserCanvasProject(
	ctx context.Context,
	raw json.RawMessage,
) (json.RawMessage, error) {
	user, ok := UserFromContext(ctx)
	if !ok || user.ID == "" {
		return nil, errors.New("请先登录")
	}

	project, err := canvasProjectFromRaw(user.ID, raw)
	if err != nil {
		return nil, err
	}
	saved, err := repository.SaveUserCanvasProject(project)
	if err != nil {
		return nil, err
	}
	if saved.DeletedAt != "" {
		return nil, errors.New("画布项目已删除")
	}
	if err := syncJSONStorageRefs(user.ID, model.StorageRefProject, saved.ID, []byte(saved.ProjectData)); err != nil {
		return nil, err
	}
	syncCanvasStorageOrigins(user.ID, saved.ID, saved.ProjectData)
	return json.RawMessage(saved.ProjectData), nil
}

func SyncCurrentUserCanvasProjects(
	ctx context.Context,
	rawProjects []json.RawMessage,
) ([]json.RawMessage, error) {
	user, ok := UserFromContext(ctx)
	if !ok || user.ID == "" {
		return nil, errors.New("请先登录")
	}

	projects := make([]model.CanvasProject, 0, len(rawProjects))
	for _, raw := range rawProjects {
		project, err := canvasProjectFromRaw(user.ID, raw)
		if err != nil {
			return nil, err
		}
		projects = append(projects, project)
	}

	saved, err := repository.SaveUserCanvasProjects(user.ID, projects)
	if err != nil {
		return nil, err
	}
	for _, project := range saved {
		if project.DeletedAt != "" {
			continue
		}
		if err := syncJSONStorageRefs(user.ID, model.StorageRefProject, project.ID, []byte(project.ProjectData)); err != nil {
			return nil, err
		}
		syncCanvasStorageOrigins(user.ID, project.ID, project.ProjectData)
	}
	return canvasProjectData(saved), nil
}

func DeleteCurrentUserCanvasProjects(
	ctx context.Context,
	projectIDs []string,
) error {
	user, ok := UserFromContext(ctx)
	if !ok || user.ID == "" {
		return errors.New("请先登录")
	}

	ids := uniqueTrimmedStorageIDs(projectIDs)
	if len(ids) == 0 {
		return errors.New("画布项目参数无效")
	}

	objectIDs, err := collectProjectReleaseObjectIDs(user.ID, ids)
	if err != nil {
		return err
	}
	if err := repository.SoftDeleteUserCanvasProjects(
		user.ID,
		ids,
		time.Now().UTC().Format(time.RFC3339Nano),
	); err != nil {
		return err
	}
	for _, projectID := range ids {
		if err := syncJSONStorageRefs(user.ID, model.StorageRefProject, projectID, nil); err != nil {
			return err
		}
		if err := deleteCanvasProjectTasksAndRefs(user.ID, projectID); err != nil {
			return err
		}
	}
	return releaseUnreferencedStorageObjects(ctx, user.ID, objectIDs)
}

func collectProjectReleaseObjectIDs(userID string, projectIDs []string) ([]string, error) {
	projectSet := map[string]struct{}{}
	for _, id := range projectIDs {
		projectSet[id] = struct{}{}
	}
	refs, err := repository.ListStorageObjectRefsByUser(userID)
	if err != nil {
		return nil, err
	}
	objectIDs := make([]string, 0)
	for _, ref := range refs {
		if ref.RefType == model.StorageRefProject {
			if _, ok := projectSet[ref.RefID]; ok {
				objectIDs = append(objectIDs, ref.ObjectID)
			}
		}
	}
	for _, projectID := range projectIDs {
		images, err := repository.ListUserCanvasImageTasksBySource(userID, projectID, nil)
		if err != nil {
			return nil, err
		}
		for _, task := range images {
			if id := serverStorageObjectID(task.StorageKey); id != "" {
				objectIDs = append(objectIDs, id)
			}
		}
		audios, err := repository.ListUserCanvasAudioTasksBySource(userID, projectID, nil)
		if err != nil {
			return nil, err
		}
		for _, task := range audios {
			if id := serverStorageObjectID(task.StorageKey); id != "" {
				objectIDs = append(objectIDs, id)
			}
		}
	}
	return objectIDs, nil
}

func deleteCanvasProjectTasksAndRefs(userID, projectID string) error {
	images, err := repository.ListUserCanvasImageTasksBySource(userID, projectID, nil)
	if err != nil {
		return err
	}
	audios, err := repository.ListUserCanvasAudioTasksBySource(userID, projectID, nil)
	if err != nil {
		return err
	}
	if err := repository.DeleteUserCanvasTasks(userID, projectID, nil); err != nil {
		return err
	}
	for _, task := range images {
		if err := syncTaskStorageRef(userID, model.StorageRefCanvasImageTask, task.ID, ""); err != nil {
			return err
		}
	}
	for _, task := range audios {
		if err := syncTaskStorageRef(userID, model.StorageRefCanvasAudioTask, task.ID, ""); err != nil {
			return err
		}
	}
	return nil
}
