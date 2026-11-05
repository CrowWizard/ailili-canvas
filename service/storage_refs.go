package service

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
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

type StorageUsageBucket struct {
	Bytes       int64             `json:"bytes"`
	ObjectCount int64             `json:"objectCount"`
	Files       []StorageFileItem `json:"files"`
}

type StorageProjectUsage struct {
	ID              string            `json:"id"`
	ReferencedBytes int64             `json:"referencedBytes"`
	ExclusiveBytes  int64             `json:"exclusiveBytes"`
	ObjectCount     int64             `json:"objectCount"`
	ReferencedFiles []StorageFileItem `json:"referencedFiles"`
	ExclusiveFiles  []StorageFileItem `json:"exclusiveFiles"`
}

type StorageUsage struct {
	UsedBytes   int64                 `json:"usedBytes"`
	ObjectCount int64                 `json:"objectCount"`
	Projects    []StorageProjectUsage `json:"projects"`
	Canvas      StorageUsageBucket    `json:"canvas"`
	Assets      StorageUsageBucket    `json:"assets"`
	Images      StorageUsageBucket    `json:"images"`
	Videos      StorageUsageBucket    `json:"videos"`
	Orphans     StorageUsageBucket    `json:"orphans"`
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
	showcaseFiles, err := repository.ListShowcaseFilesForStorageRefs()
	if err != nil {
		return err
	}
	for _, file := range showcaseFiles {
		add(file.OwnerUserID, model.StorageRefShowcase, file.WorkID, file.ObjectID)
	}

	return repository.ReplaceAllStorageObjectRefs(refs)
}

func CurrentUserStorageUsage(ctx context.Context) (StorageUsage, error) {
	user, ok := UserFromContext(ctx)
	if !ok || user.ID == "" {
		return StorageUsage{}, errors.New("请先登录")
	}
	usage := StorageUsage{Projects: []StorageProjectUsage{}}
	usedBytes, objectCount, err := repository.SumStorageBytesByCreator(user.ID)
	if err != nil {
		return StorageUsage{}, err
	}
	usage.UsedBytes = usedBytes
	usage.ObjectCount = objectCount

	objects, err := repository.ListStorageObjectsByCreator(user.ID)
	if err != nil {
		return StorageUsage{}, err
	}
	objectByID := map[string]model.StorageObject{}
	bytesByID := map[string]int64{}
	for _, object := range objects {
		objectByID[object.ID] = object
		bytesByID[object.ID] = object.Bytes
	}
	refs, err := repository.ListStorageObjectRefsByUser(user.ID)
	if err != nil {
		return StorageUsage{}, err
	}
	taskSource, err := canvasTaskSourceByID(user.ID)
	if err != nil {
		return StorageUsage{}, err
	}

	refsByObject := map[string][]model.StorageObjectRef{}
	for _, ref := range refs {
		refsByObject[ref.ObjectID] = append(refsByObject[ref.ObjectID], ref)
	}
	projectUsage := map[string]*StorageProjectUsage{}
	canvasObjects := map[string]struct{}{}
	assetObjects := map[string]struct{}{}
	imageObjects := map[string]struct{}{}
	videoObjects := map[string]struct{}{}
	canvasRefIDs := map[string]string{}
	assetRefIDs := map[string]string{}
	imageRefIDs := map[string]string{}
	videoRefIDs := map[string]string{}
	referenced := map[string]struct{}{}
	for objectID, objectRefs := range refsByObject {
		object, exists := objectByID[objectID]
		if !exists {
			continue
		}
		referenced[objectID] = struct{}{}
		projectIDs := map[string]struct{}{}
		for _, ref := range objectRefs {
			switch ref.RefType {
			case model.StorageRefProject:
				projectIDs[ref.RefID] = struct{}{}
			case model.StorageRefCanvasImageTask, model.StorageRefCanvasAudioTask, model.StorageRefImageOperation:
				if sourceID := taskSource[ref.RefID]; sourceID != "" {
					projectIDs[sourceID] = struct{}{}
				}
			}
		}
		exclusiveProject := exclusiveProjectID(objectRefs, taskSource)
		for projectID := range projectIDs {
			item := projectUsage[projectID]
			if item == nil {
				item = &StorageProjectUsage{ID: projectID, ReferencedFiles: []StorageFileItem{}, ExclusiveFiles: []StorageFileItem{}}
				projectUsage[projectID] = item
			}
			item.ReferencedBytes += object.Bytes
			item.ObjectCount++
			item.ReferencedFiles = append(item.ReferencedFiles, storageFileItem(object, model.StorageRefProject, projectID))
			if exclusiveProject == projectID {
				item.ExclusiveBytes += object.Bytes
				item.ExclusiveFiles = append(item.ExclusiveFiles, storageFileItem(object, model.StorageRefProject, projectID))
			}
		}
		category, refID := primaryStorageCategory(objectRefs, taskSource)
		switch category {
		case "canvas":
			canvasObjects[objectID] = struct{}{}
			canvasRefIDs[objectID] = refID
		case "asset":
			assetObjects[objectID] = struct{}{}
			assetRefIDs[objectID] = refID
		case "image":
			imageObjects[objectID] = struct{}{}
			imageRefIDs[objectID] = refID
		case "video":
			videoObjects[objectID] = struct{}{}
			videoRefIDs[objectID] = refID
		}
	}
	for _, item := range projectUsage {
		sortStorageFiles(item.ReferencedFiles)
		sortStorageFiles(item.ExclusiveFiles)
		usage.Projects = append(usage.Projects, *item)
	}
	sort.Slice(usage.Projects, func(i, j int) bool {
		return usage.Projects[i].ExclusiveBytes > usage.Projects[j].ExclusiveBytes
	})
	usage.Canvas = storageUsageBucket(canvasObjects, objectByID, model.StorageRefProject, canvasRefIDs)
	usage.Assets = storageUsageBucket(assetObjects, objectByID, model.StorageRefAsset, assetRefIDs)
	usage.Images = storageUsageBucket(imageObjects, objectByID, model.StorageRefImageLog, imageRefIDs)
	usage.Videos = storageUsageBucket(videoObjects, objectByID, model.StorageRefVideoLog, videoRefIDs)
	orphanObjects := map[string]struct{}{}
	for objectID := range bytesByID {
		if _, ok := referenced[objectID]; !ok {
			orphanObjects[objectID] = struct{}{}
		}
	}
	usage.Orphans = storageUsageBucket(orphanObjects, objectByID, "", nil)
	if err := attachOrphanOrigins(user.ID, objectByID, usage.Orphans.Files); err != nil {
		return StorageUsage{}, err
	}
	return usage, nil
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

func exclusiveProjectID(refs []model.StorageObjectRef, taskSource map[string]string) string {
	projectID := ""
	for _, ref := range refs {
		switch ref.RefType {
		case model.StorageRefProject:
			if projectID != "" && projectID != ref.RefID {
				return ""
			}
			projectID = ref.RefID
		case model.StorageRefCanvasImageTask, model.StorageRefCanvasAudioTask, model.StorageRefImageOperation:
			sourceID := taskSource[ref.RefID]
			if sourceID == "" {
				continue
			}
			if projectID != "" && projectID != sourceID {
				return ""
			}
			projectID = sourceID
		default:
			return ""
		}
	}
	return projectID
}

func primaryStorageCategory(refs []model.StorageObjectRef, taskSource map[string]string) (string, string) {
	projectID, assetID, imageID, videoID := "", "", "", ""
	hasCanvasTask := false
	for _, ref := range refs {
		switch ref.RefType {
		case model.StorageRefProject:
			if projectID == "" {
				projectID = ref.RefID
			}
		case model.StorageRefAsset:
			if assetID == "" {
				assetID = ref.RefID
			}
		case model.StorageRefImageLog:
			if imageID == "" {
				imageID = ref.RefID
			}
		case model.StorageRefVideoLog:
			if videoID == "" {
				videoID = ref.RefID
			}
		case model.StorageRefCanvasImageTask, model.StorageRefCanvasAudioTask, model.StorageRefImageOperation:
			hasCanvasTask = true
			if projectID == "" {
				projectID = taskSource[ref.RefID]
			}
		}
	}
	if projectID != "" || hasCanvasTask {
		return "canvas", projectID
	}
	if assetID != "" {
		return "asset", assetID
	}
	if imageID != "" {
		return "image", imageID
	}
	if videoID != "" {
		return "video", videoID
	}
	return "", ""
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

func storageUsageBucket(ids map[string]struct{}, objectByID map[string]model.StorageObject, refType string, refIDs map[string]string) StorageUsageBucket {
	bucket := StorageUsageBucket{Files: []StorageFileItem{}}
	for id := range ids {
		object, ok := objectByID[id]
		if !ok {
			continue
		}
		bucket.Bytes += object.Bytes
		bucket.ObjectCount++
		bucket.Files = append(bucket.Files, storageFileItem(object, refType, refIDs[id]))
	}
	sortStorageFiles(bucket.Files)
	return bucket
}

func storageFileItem(object model.StorageObject, refType, refID string) StorageFileItem {
	url := publicStorageObjectURL(object)
	if url == "" {
		url = "/api/files/" + object.ID + "/content"
	}
	projectID := strings.TrimSpace(object.SourceProjectID)
	if projectID == "" {
		projectID = refID
	}
	origin := parseStorageOrigin(object.OriginJSON)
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

func sortStorageFiles(files []StorageFileItem) {
	sort.Slice(files, func(i, j int) bool { return files[i].Bytes > files[j].Bytes })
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
