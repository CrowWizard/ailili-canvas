package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
)

const serverStorageKeyPrefix = "server:"

type StorageOriginRef struct {
	Kind       string `json:"kind"`
	Role       string `json:"role,omitempty"`
	StorageKey string `json:"storageKey,omitempty"`
	URL        string `json:"url,omitempty"`
	MimeType   string `json:"mimeType,omitempty"`
	Title      string `json:"title,omitempty"`
	Content    string `json:"content,omitempty"`
}

type StorageFileItem struct {
	ID           string             `json:"id"`
	URL          string             `json:"url"`
	MimeType     string             `json:"mimeType"`
	Bytes        int64              `json:"bytes"`
	RefType      string             `json:"refType"`
	RefID        string             `json:"refId"`
	Prompt       string             `json:"prompt,omitempty"`
	ProjectID    string             `json:"projectId,omitempty"`
	ProjectTitle string             `json:"projectTitle,omitempty"`
	Title        string             `json:"title,omitempty"`
	Width        int                `json:"width,omitempty"`
	Height       int                `json:"height,omitempty"`
	Settings     map[string]any     `json:"settings,omitempty"`
	References   []StorageOriginRef `json:"references,omitempty"`
}

type StorageCleanupResult struct {
	DeletedCount int64 `json:"deletedCount"`
	DeletedBytes int64 `json:"deletedBytes"`
}

func RebuildStorageObjectRefs() error {
	if _, err := repository.DB(); err != nil {
		return err
	}
	refs := make([]model.StorageObjectRef, 0)
	seen := map[string]struct{}{}
	add := func(userID, refType, refID, objectID string) {
		appendStorageObjectRef(&refs, seen, userID, refType, refID, objectID)
	}

	projects, err := repository.ListLiveCanvasProjectsForStorageRefs()
	if err != nil {
		return err
	}
	for _, project := range projects {
		for _, objectID := range collectServerStorageObjectIDs([]byte(project.WorkspaceData)) {
			add(project.UserID, model.StorageRefProject, project.ID, objectID)
		}
		for _, objectID := range collectServerStorageObjectIDs([]byte(project.MetadataData)) {
			add(project.UserID, model.StorageRefProject, project.ID, objectID)
		}
	}
	flows, err := repository.ListLiveFlowsForStorageRefs()
	if err != nil {
		return err
	}
	for _, flow := range flows {
		for _, objectID := range collectServerStorageObjectIDs([]byte(flow.Data)) {
			add(flow.UserID, model.StorageRefProject, flow.ProjectID, objectID)
		}
	}
	versions, err := repository.ListLiveFlowVersionDataForStorageRefs()
	if err != nil {
		return err
	}
	for _, version := range versions {
		for _, objectID := range collectServerStorageObjectIDs([]byte(version.Data)) {
			add(version.UserID, model.StorageRefProject, version.ProjectID, objectID)
		}
	}
	configs, err := repository.ListUserConfigsForStorageRefs()
	if err != nil {
		return err
	}
	for _, config := range configs {
		for _, ref := range assetStorageObjectRefs(config.UserID, []byte(config.AssetData)) {
			add(ref.UserID, ref.RefType, ref.RefID, ref.ObjectID)
		}
		for _, ref := range imageHistoryStorageObjectRefs(config.UserID, []byte(config.ImageHistory)) {
			add(ref.UserID, ref.RefType, ref.RefID, ref.ObjectID)
		}
	}

	imageLogs, err := repository.ListLiveImageGenerationLogsForStorageRefs()
	if err != nil {
		return err
	}
	for _, log := range imageLogs {
		for _, objectID := range collectServerStorageObjectIDs([]byte(log.PayloadJSON)) {
			add(log.UserID, model.StorageRefImageLog, log.ID, objectID)
		}
	}
	videoLogs, err := repository.ListLiveVideoGenerationLogsForStorageRefs()
	if err != nil {
		return err
	}
	for _, log := range videoLogs {
		for _, objectID := range collectServerStorageObjectIDs([]byte(log.PayloadJSON)) {
			add(log.UserID, model.StorageRefVideoLog, log.ID, objectID)
		}
	}

	imageTasks, err := repository.ListCanvasImageTasksForStorageRefs()
	if err != nil {
		return err
	}
	for _, task := range imageTasks {
		for _, objectID := range canvasImageTaskStorageIDs(task) {
			add(task.UserID, model.StorageRefCanvasImageTask, task.ID, objectID)
		}
	}
	operations, err := repository.ListImageOperationsForStorageRefs()
	if err != nil {
		return err
	}
	for _, operation := range operations {
		for _, id := range repository.ImageOperationStorageIDs(operation) {
			add(operation.UserID, model.StorageRefImageOperation, operation.ID, id)
		}
	}
	audioTasks, err := repository.ListCanvasAudioTasksForStorageRefs()
	if err != nil {
		return err
	}
	for _, task := range audioTasks {
		for _, id := range canvasAudioTaskStorageIDs(task) {
			add(task.UserID, model.StorageRefCanvasAudioTask, task.ID, id)
		}
	}
	videoRefs, err := repository.ListVideoTaskInputRefs()
	if err != nil {
		return err
	}
	for _, ref := range videoRefs {
		add(ref.UserID, ref.RefType, ref.RefID, ref.ObjectID)
	}
	showcaseFiles, err := repository.ListShowcaseFilesForStorageRefs()
	if err != nil {
		return err
	}
	for _, file := range showcaseFiles {
		add(file.OwnerUserID, model.StorageRefShowcase, file.WorkID, file.ObjectID)
	}

	outputRefs, err := repository.ListCanvasOutputStorageRefs()
	if err != nil {
		return err
	}
	for _, ref := range outputRefs {
		add(ref.UserID, ref.RefType, ref.RefID, ref.ObjectID)
	}
	inputRefs, err := repository.ListCanvasAttemptInputRefs()
	if err != nil {
		return err
	}
	for _, ref := range inputRefs {
		add(ref.UserID, ref.RefType, ref.RefID, ref.ObjectID)
	}
	graphPayloads, err := repository.ListCanvasGraphStoragePayloads()
	if err != nil {
		return err
	}
	for _, payload := range graphPayloads {
		for _, objectID := range collectServerStorageObjectIDs([]byte(payload.Payload)) {
			add(payload.UserID, model.StorageRefProject, payload.ProjectID, objectID)
		}
	}
	return repository.ReplaceAllStorageObjectRefs(refs)
}

func CurrentUserStorageUsage(ctx context.Context) (repository.StorageTotal, error) {
	user, ok := UserFromContext(ctx)
	if !ok || user.ID == "" {
		return repository.StorageTotal{}, errors.New("请先登录")
	}
	return repository.ReadStorageTotal(ctx, user.ID)
}
func CleanupCurrentUserOrphanStorage(ctx context.Context) (StorageCleanupResult, error) {
	user, ok := UserFromContext(ctx)
	if !ok || user.ID == "" {
		return StorageCleanupResult{}, errors.New("请先登录")
	}
	ids, err := repository.ListUnreferencedStorageObjectIDs(user.ID)
	if err != nil {
		return StorageCleanupResult{}, err
	}
	return deleteOwnedStorageObjects(ctx, user.ID, ids)
}

func syncJSONStorageRefs(ctx context.Context, userID, refType, refID string, raw []byte) error {
	if refType == model.StorageRefProject {
		return repository.SyncCanvasProjectStorageRefs(ctx, userID, refID, canvasProjectStorageObjectIDs)
	}
	return repository.ReplaceStorageObjectRefs(ctx, userID, refType, refID, collectServerStorageObjectIDs(raw))
}

func canvasProjectStorageObjectIDs(payloads []string) []string {
	ids := make([]string, 0)
	for _, payload := range payloads {
		ids = append(ids, collectServerStorageObjectIDs([]byte(payload))...)
	}
	return uniqueTrimmedStorageIDs(ids)
}

func syncAssetStorageRefs(ctx context.Context, userID string, raw []byte) error {
	return repository.ReplaceStorageObjectRefsByType(ctx, userID, model.StorageRefAsset, assetStorageObjectRefs(userID, raw))
}

func syncTaskStorageRef(userID, refType, taskID, storageKey string) error {
	objectID := serverStorageObjectID(storageKey)
	var ids []string
	if objectID != "" {
		ids = []string{objectID}
	}
	return repository.ReplaceStorageObjectRefs(context.Background(), userID, refType, taskID, ids)
}

func canvasImageTaskStorageIDs(task model.CanvasImageTask) []string {
	raw, _ := json.Marshal(append([]string{task.StorageKey, task.ImageURL}, task.ImageURLs...))
	return collectServerStorageObjectIDs(raw)
}

func canvasAudioTaskStorageIDs(task model.CanvasAudioTask) []string {
	return uniqueTrimmedStorageIDs([]string{serverStorageObjectID(task.StorageKey), serverStorageObjectID(task.SubtitleStorageKey), serverStorageObjectID(task.DownloadStorageKey)})
}

func releaseUnreferencedStorageObjects(ctx context.Context, userID string, objectIDs []string) error {
	_, err := deleteOwnedStorageObjects(ctx, userID, objectIDs)
	return err
}

func deleteOwnedStorageObjects(ctx context.Context, userID string, objectIDs []string) (StorageCleanupResult, error) {
	ids := uniqueTrimmedStorageIDs(objectIDs)
	if len(ids) == 0 {
		return StorageCleanupResult{}, nil
	}
	counts, err := repository.CountStorageObjectRefsByIDs(ids)
	if err != nil {
		return StorageCleanupResult{}, err
	}
	objects, err := repository.ListStorageObjectsByCreator(userID)
	if err != nil {
		return StorageCleanupResult{}, err
	}
	bytesByID := map[string]int64{}
	owned := map[string]struct{}{}
	for _, object := range objects {
		bytesByID[object.ID] = object.Bytes
		owned[object.ID] = struct{}{}
	}
	var result StorageCleanupResult
	for _, id := range ids {
		if _, ok := owned[id]; !ok || counts[id] > 0 {
			continue
		}
		size := bytesByID[id]
		if err := DeleteStorageObject(ctx, id, nil); err != nil {
			return result, err
		}
		result.DeletedCount++
		result.DeletedBytes += size
	}
	return result, nil
}

func collectServerStorageObjectIDs(raw []byte) []string {
	if len(raw) == 0 {
		return nil
	}
	var value any
	if json.Unmarshal(raw, &value) != nil {
		return nil
	}
	seen := map[string]struct{}{}
	var walk func(any)
	walk = func(value any) {
		switch item := value.(type) {
		case map[string]any:
			for _, child := range item {
				walk(child)
			}
		case []any:
			for _, child := range item {
				walk(child)
			}
		case string:
			if id := serverStorageObjectID(item); id != "" {
				seen[id] = struct{}{}
			} else if strings.HasPrefix(item, "/api/files/") {
				id, suffix, ok := strings.Cut(strings.TrimPrefix(item, "/api/files/"), "/")
				if ok && id != "" && suffix == "content" && !strings.ContainsAny(id, "?#%\\ \t\r\n") {
					seen[id] = struct{}{}
				}
			}
		}
	}
	walk(value)
	ids := make([]string, 0, len(seen))
	for id := range seen {
		ids = append(ids, id)
	}
	return ids
}

func serverStorageObjectID(storageKey string) string {
	key := strings.TrimSpace(storageKey)
	if !strings.HasPrefix(key, serverStorageKeyPrefix) {
		return ""
	}
	return strings.TrimSpace(strings.TrimPrefix(key, serverStorageKeyPrefix))
}

func assetStorageObjectRefs(userID string, raw []byte) []model.StorageObjectRef {
	var payload struct {
		Assets []json.RawMessage `json:"assets"`
	}
	if len(raw) == 0 || json.Unmarshal(raw, &payload) != nil {
		return nil
	}
	refs := make([]model.StorageObjectRef, 0)
	seen := map[string]struct{}{}
	for _, asset := range payload.Assets {
		var meta struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(asset, &meta) != nil || strings.TrimSpace(meta.ID) == "" {
			continue
		}
		for _, objectID := range collectServerStorageObjectIDs(asset) {
			appendStorageObjectRef(&refs, seen, userID, model.StorageRefAsset, meta.ID, objectID)
		}
	}
	return refs
}

func imageHistoryStorageObjectRefs(userID string, raw []byte) []model.StorageObjectRef {
	var payload struct {
		Logs []json.RawMessage `json:"logs"`
	}
	if len(raw) == 0 || json.Unmarshal(raw, &payload) != nil {
		return nil
	}
	refs := make([]model.StorageObjectRef, 0)
	seen := map[string]struct{}{}
	for _, log := range payload.Logs {
		var meta struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(log, &meta) != nil || strings.TrimSpace(meta.ID) == "" {
			continue
		}
		for _, objectID := range collectServerStorageObjectIDs(log) {
			appendStorageObjectRef(&refs, seen, userID, model.StorageRefImageLog, meta.ID, objectID)
		}
	}
	return refs
}

func syncImageHistoryStorageRefs(ctx context.Context, userID string, raw []byte) error {
	var payload struct {
		Logs []json.RawMessage `json:"logs"`
	}
	if len(raw) == 0 || json.Unmarshal(raw, &payload) != nil {
		return nil
	}
	for _, log := range payload.Logs {
		var meta struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(log, &meta) != nil || strings.TrimSpace(meta.ID) == "" {
			continue
		}
		if err := syncJSONStorageRefs(ctx, userID, model.StorageRefImageLog, meta.ID, log); err != nil {
			return err
		}
	}
	return nil
}

func appendStorageObjectRef(refs *[]model.StorageObjectRef, seen map[string]struct{}, userID, refType, refID, objectID string) {
	userID = strings.TrimSpace(userID)
	refType = strings.TrimSpace(refType)
	refID = strings.TrimSpace(refID)
	objectID = strings.TrimSpace(objectID)
	if userID == "" || strings.HasPrefix(userID, "anonymous-") || refType == "" || refID == "" || objectID == "" {
		return
	}
	key := userID + "\x00" + refType + "\x00" + refID + "\x00" + objectID
	if _, ok := seen[key]; ok {
		return
	}
	seen[key] = struct{}{}
	*refs = append(*refs, model.StorageObjectRef{ObjectID: objectID, RefType: refType, RefID: refID, UserID: userID})
}

func canvasTaskSourceByID(userID string) (map[string]string, error) {
	images, audios, err := repository.ListUserCanvasTaskSources(userID)
	if err != nil {
		return nil, err
	}
	result := map[string]string{}
	for _, task := range images {
		result[task.ID] = task.SourceID
	}
	for _, task := range audios {
		result[task.ID] = task.SourceID
	}
	operations, err := repository.ListUserImageOperationSources(userID)
	if err != nil {
		return nil, err
	}
	for _, operation := range operations {
		result[operation.ID] = operation.ProjectID
	}
	return result, nil
}

func storageFileItem(object model.StorageObject, refType, refID string) StorageFileItem {
	url := publicStorageObjectURL(object)
	if url == "" {
		url = "/api/files/" + object.ID + "/content"
	}
	projectID := strings.TrimSpace(object.SourceProjectID)
	if projectID == "" && refType == model.StorageRefProject {
		projectID = refID
	}
	origin := parseStorageOrigin(object.OriginJSON)
	if origin.Width == 0 {
		origin.Width = object.Width
	}
	if origin.Height == 0 {
		origin.Height = object.Height
	}
	return StorageFileItem{
		ID:           object.ID,
		URL:          url,
		MimeType:     object.MimeType,
		Bytes:        object.Bytes,
		RefType:      refType,
		RefID:        refID,
		Prompt:       firstNonEmptyString(strings.TrimSpace(object.Prompt), origin.Prompt),
		ProjectID:    firstNonEmptyString(projectID, origin.ProjectID),
		ProjectTitle: firstNonEmptyString(strings.TrimSpace(object.SourceTitle), origin.ProjectTitle),
		Title:        origin.Title,
		Width:        origin.Width,
		Height:       origin.Height,
		Settings:     origin.Settings,
		References:   origin.References,
	}
}

func uniqueTrimmedStorageIDs(ids []string) []string {
	seen := map[string]struct{}{}
	result := make([]string, 0, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}
	return result
}
