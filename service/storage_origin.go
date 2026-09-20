package service

import (
	"encoding/json"
	"net/url"
	"strings"

	"github.com/tigerowo/infinite-canvas/model"
	"github.com/tigerowo/infinite-canvas/repository"
)

type storageOriginRef = StorageOriginRef

func syncCanvasStorageOrigins(userID, projectID, raw string) {
	title, origins := canvasMediaOrigins(raw, nil, nil)
	for objectID, origin := range origins {
		_ = repository.UpdateStorageObjectOrigin(userID, objectID, projectID, origin.Prompt, firstNonEmptyString(origin.ProjectTitle, title), encodeStorageOrigin(origin))
	}
}

func attachOrphanOrigins(userID string, objectByID map[string]model.StorageObject, files []StorageFileItem) error {
	missing := false
	for _, file := range files {
		if strings.TrimSpace(file.ProjectID) == "" || strings.TrimSpace(file.Prompt) == "" || len(file.References) == 0 {
			missing = true
			break
		}
	}
	scanned := map[string]storageOrigin{}
	if missing {
		projects, err := repository.ListUserCanvasProjectsIncludingDeleted(userID)
		if err != nil {
			return err
		}
		byURL := map[string]string{}
		byFile := map[string]string{}
		for id, object := range objectByID {
			if publicURL := publicStorageObjectURL(object); publicURL != "" {
				byURL[publicURL] = id
			}
			if name := objectFileName(object.ObjectKey); name != "" {
				byFile[name] = id
			}
		}
		for _, project := range projects {
			projectData, err := canvasProjectStorageJSON(project)
			if err != nil {
				continue
			}
			title, origins := canvasMediaOrigins(projectData, byURL, byFile)
			for objectID, origin := range origins {
				if current, exists := scanned[objectID]; exists && current.Prompt != "" && len(current.References) > 0 {
					continue
				}
				if origin.ProjectID == "" {
					origin.ProjectID = project.ID
				}
				if origin.ProjectTitle == "" {
					origin.ProjectTitle = title
				}
				scanned[objectID] = origin
			}
		}
		if err := mergeVideoLogOrigins(userID, scanned, byURL); err != nil {
			return err
		}
	}
	for i, file := range files {
		origin := parseStorageOrigin(objectByID[file.ID].OriginJSON)
		scannedOrigin := scanned[file.ID]
		if files[i].ProjectID == "" {
			files[i].ProjectID = firstNonEmptyString(origin.ProjectID, scannedOrigin.ProjectID)
		}
		if files[i].ProjectTitle == "" {
			files[i].ProjectTitle = firstNonEmptyString(origin.ProjectTitle, scannedOrigin.ProjectTitle, objectByID[file.ID].SourceTitle)
		}
		if files[i].Prompt == "" {
			files[i].Prompt = firstNonEmptyString(origin.Prompt, scannedOrigin.Prompt)
		}
		if files[i].Title == "" {
			files[i].Title = firstNonEmptyString(origin.Title, scannedOrigin.Title)
		}
		if files[i].Width == 0 {
			files[i].Width = origin.Width
			if files[i].Width == 0 {
				files[i].Width = scannedOrigin.Width
			}
		}
		if files[i].Height == 0 {
			files[i].Height = origin.Height
			if files[i].Height == 0 {
				files[i].Height = scannedOrigin.Height
			}
		}
		if len(files[i].References) == 0 {
			files[i].References = origin.References
		}
		if len(files[i].References) == 0 {
			files[i].References = scannedOrigin.References
		}
		if len(files[i].Settings) == 0 {
			files[i].Settings = origin.Settings
		}
		if len(files[i].Settings) == 0 {
			files[i].Settings = scannedOrigin.Settings
		}
		if files[i].ProjectID != "" || files[i].Prompt != "" || len(files[i].References) > 0 || len(files[i].Settings) > 0 {
			merged := storageOrigin{ProjectID: files[i].ProjectID, ProjectTitle: files[i].ProjectTitle, Prompt: files[i].Prompt, Title: files[i].Title, Width: files[i].Width, Height: files[i].Height, Settings: files[i].Settings, References: files[i].References}
			_ = repository.UpdateStorageObjectOrigin(userID, file.ID, files[i].ProjectID, files[i].Prompt, files[i].ProjectTitle, encodeStorageOrigin(merged))
		}
	}
	return nil
}

type storageOrigin struct {
	ProjectID    string             `json:"projectId,omitempty"`
	ProjectTitle string             `json:"projectTitle,omitempty"`
	Prompt       string             `json:"prompt,omitempty"`
	Title        string             `json:"title,omitempty"`
	Width        int                `json:"width,omitempty"`
	Height       int                `json:"height,omitempty"`
	Settings     map[string]any     `json:"settings,omitempty"`
	References   []storageOriginRef `json:"references,omitempty"`
}

func canvasMediaOrigins(raw string, byURL map[string]string, byFile map[string]string) (string, map[string]storageOrigin) {
	origins := map[string]storageOrigin{}
	var data map[string]any
	if json.Unmarshal([]byte(raw), &data) != nil {
		return "", origins
	}
	title := jsonString(data["title"])
	nodes, _ := data["nodes"].([]any)
	connections, _ := data["connections"].([]any)
	nodeByID := map[string]map[string]any{}
	for _, item := range nodes {
		node, _ := item.(map[string]any)
		if id := jsonString(node["id"]); id != "" {
			nodeByID[id] = node
		}
	}
	incoming := map[string][]string{}
	for _, item := range connections {
		connection, _ := item.(map[string]any)
		toID := jsonString(connection["toNodeId"])
		fromID := jsonString(connection["fromNodeId"])
		if toID == "" || fromID == "" {
			continue
		}
		incoming[toID] = append(incoming[toID], fromID)
	}
	for _, item := range nodes {
		node, _ := item.(map[string]any)
		meta, _ := node["metadata"].(map[string]any)
		if meta == nil {
			continue
		}
		objectIDs := objectIDsFromMedia(meta, byURL, byFile)
		if len(objectIDs) == 0 {
			continue
		}
		prompt := firstNonEmptyString(jsonString(meta["prompt"]), jsonString(meta["panoramaSourcePrompt"]), jsonString(meta["panoramaFinalPrompt"]))
		refs := collectNodeOriginRefs(jsonString(node["id"]), nodeByID, incoming, meta)
		settings := snapshotOriginSettings(meta)
		for _, objectID := range objectIDs {
			if objectID == "" {
				continue
			}
			origins[objectID] = storageOrigin{
				ProjectTitle: title,
				Prompt:       prompt,
				Title:        jsonString(node["title"]),
				Width:        jsonInt(node["width"]),
				Height:       jsonInt(node["height"]),
				Settings:     settings,
				References:   filterSelfOriginRefs(refs, objectID),
			}
		}
	}
	return title, origins
}

func collectNodeOriginRefs(nodeID string, nodeByID map[string]map[string]any, incoming map[string][]string, meta map[string]any) []storageOriginRef {
	refs := []storageOriginRef{}
	seen := map[string]struct{}{}
	add := func(ref storageOriginRef) {
		if ref.Kind == "" {
			return
		}
		if ref.Kind == "text" && strings.TrimSpace(ref.Content) == "" {
			return
		}
		if ref.Kind != "text" && ref.StorageKey == "" && !strings.HasPrefix(ref.URL, "http") {
			return
		}
		key := ref.Kind + "|" + ref.Role + "|" + ref.StorageKey + "|" + ref.Content
		if _, exists := seen[key]; exists {
			return
		}
		seen[key] = struct{}{}
		refs = append(refs, ref)
	}
	for _, fromID := range incoming[nodeID] {
		add(snapshotOriginNode(nodeByID[fromID], "input"))
	}
	if values, ok := meta["references"].([]any); ok {
		for _, value := range values {
			add(snapshotOriginKey(jsonString(value), "reference"))
		}
	}
	add(snapshotOriginNode(nodeByID[jsonString(meta["firstFrameNodeId"])], "firstFrame"))
	add(snapshotOriginNode(nodeByID[jsonString(meta["lastFrameNodeId"])], "lastFrame"))
	if values, ok := meta["klingImageNodeIds"].([]any); ok {
		for _, value := range values {
			add(snapshotOriginNode(nodeByID[jsonString(value)], "klingImage"))
		}
	}
	if values, ok := meta["klingMultiPrompt"].([]any); ok {
		for _, value := range values {
			item, _ := value.(map[string]any)
			add(snapshotOriginNode(nodeByID[jsonString(item["textNodeId"])], "klingPrompt"))
		}
	}
	return refs
}

func snapshotOriginNode(node map[string]any, role string) storageOriginRef {
	if node == nil {
		return storageOriginRef{}
	}
	meta, _ := node["metadata"].(map[string]any)
	if meta == nil {
		meta = map[string]any{}
	}
	kind := jsonString(node["type"])
	if kind == "panorama" {
		kind = "image"
	}
	ref := storageOriginRef{
		Kind:       kind,
		Role:       role,
		StorageKey: jsonString(meta["storageKey"]),
		URL:        jsonString(meta["content"]),
		MimeType:   jsonString(meta["mimeType"]),
		Title:      jsonString(node["title"]),
	}
	if kind == "text" {
		ref.Content = firstNonEmptyString(jsonString(meta["content"]), jsonString(meta["prompt"]))
		ref.URL = ""
		ref.StorageKey = ""
	}
	return ref
}

func snapshotOriginKey(value, role string) storageOriginRef {
	value = strings.TrimSpace(value)
	if value == "" {
		return storageOriginRef{}
	}
	ref := storageOriginRef{Role: role, StorageKey: value, URL: value}
	if strings.HasPrefix(value, "server:") {
		ref.Kind = "image"
		ref.URL = ""
		return ref
	}
	if strings.HasPrefix(value, "http://") || strings.HasPrefix(value, "https://") {
		ref.Kind = "image"
		ref.StorageKey = ""
		return ref
	}
	return storageOriginRef{}
}

func filterSelfOriginRefs(refs []storageOriginRef, objectID string) []storageOriginRef {
	result := make([]storageOriginRef, 0, len(refs))
	selfKey := "server:" + objectID
	for _, ref := range refs {
		if ref.StorageKey == selfKey || objectIDFromFileURL(ref.URL) == objectID {
			continue
		}
		result = append(result, ref)
	}
	return result
}

func objectIDsFromMedia(meta map[string]any, byURL map[string]string, byFile map[string]string) []string {
	ids := uniqueNonEmptyStrings(serverStorageObjectID(jsonString(meta["storageKey"])))
	content := jsonString(meta["content"])
	if content == "" {
		return ids
	}
	if id := byURL[content]; id != "" {
		ids = uniqueNonEmptyStrings(append(ids, id)...)
	}
	if id := objectIDFromFileURL(content); id != "" {
		ids = uniqueNonEmptyStrings(append(ids, id)...)
	}
	for name, id := range byFile {
		if strings.Contains(content, name) {
			ids = uniqueNonEmptyStrings(append(ids, id)...)
		}
	}
	return ids
}

func objectIDFromFileURL(value string) string {
	index := strings.Index(value, "/api/files/")
	if index < 0 {
		return ""
	}
	rest := value[index+len("/api/files/"):]
	id := rest
	if slash := strings.IndexAny(rest, "/?"); slash >= 0 {
		id = rest[:slash]
	}
	decoded, err := url.PathUnescape(id)
	if err == nil {
		id = decoded
	}
	return strings.TrimSpace(id)
}

func mergeVideoLogOrigins(userID string, origins map[string]storageOrigin, byURL map[string]string) error {
	logs, err := repository.ListLiveVideoGenerationLogsForStorageRefs()
	if err != nil {
		return err
	}
	for _, item := range logs {
		if item.UserID != userID {
			continue
		}
		var payload map[string]any
		if json.Unmarshal([]byte(item.PayloadJSON), &payload) != nil {
			continue
		}
		video, _ := payload["video"].(map[string]any)
		if video == nil {
			continue
		}
		objectID := serverStorageObjectID(jsonString(video["storageKey"]))
		if objectID == "" {
			objectID = byURL[jsonString(video["url"])]
		}
		if objectID == "" {
			continue
		}
		origin := origins[objectID]
		if origin.Prompt == "" {
			origin.Prompt = jsonString(payload["prompt"])
		}
		if len(origin.References) == 0 {
			origin.References = videoLogOriginRefs(payload)
		}
		if len(origin.Settings) == 0 {
			origin.Settings = videoLogOriginSettings(payload)
		}
		origins[objectID] = origin
	}
	return nil
}

func videoLogOriginRefs(payload map[string]any) []storageOriginRef {
	refs := []storageOriginRef{}
	addMedia := func(value any, kind, role string) {
		item, _ := value.(map[string]any)
		if item == nil {
			return
		}
		ref := storageOriginRef{
			Kind:       kind,
			Role:       role,
			StorageKey: jsonString(item["storageKey"]),
			URL:        firstNonEmptyString(jsonString(item["url"]), jsonString(item["dataUrl"])),
			MimeType:   firstNonEmptyString(jsonString(item["type"]), jsonString(item["mimeType"])),
			Title:      jsonString(item["name"]),
		}
		if strings.HasPrefix(ref.URL, "data:") {
			ref.URL = ""
		}
		if ref.StorageKey == "" && ref.URL == "" {
			return
		}
		refs = append(refs, ref)
	}
	if values, ok := payload["references"].([]any); ok {
		for _, value := range values {
			addMedia(value, "image", "reference")
		}
	}
	addMedia(payload["firstFrame"], "image", "firstFrame")
	addMedia(payload["lastFrame"], "image", "lastFrame")
	if values, ok := payload["videoReferences"].([]any); ok {
		for _, value := range values {
			addMedia(value, "video", "reference")
		}
	}
	if values, ok := payload["audioReferences"].([]any); ok {
		for _, value := range values {
			addMedia(value, "audio", "reference")
		}
	}
	return refs
}

func videoLogOriginSettings(payload map[string]any) map[string]any {
	config, _ := payload["config"].(map[string]any)
	if config == nil {
		return nil
	}
	settings := map[string]any{}
	set := func(from, to string) {
		if value := jsonString(config[from]); value != "" {
			if _, exists := settings[to]; !exists {
				settings[to] = value
			}
		}
	}
	set("model", "model")
	set("videoModel", "model")
	set("size", "size")
	set("videoSeconds", "seconds")
	set("seconds", "seconds")
	set("vquality", "vquality")
	set("videoMode", "mode")
	set("videoNegativePrompt", "negativePrompt")
	set("negativePrompt", "negativePrompt")
	set("videoGenerateAudio", "generateAudio")
	set("videoCharacterOrientation", "characterOrientation")
	set("videoWatermark", "watermark")
	set("videoMultiShot", "multiShot")
	set("videoShotType", "shotType")
	if camera := config["cameraControl"]; camera != nil {
		settings["cameraControl"] = camera
	}
	if len(settings) == 0 {
		return nil
	}
	return settings
}

func encodeStorageOrigin(origin storageOrigin) string {
	if origin.Prompt == "" && origin.ProjectID == "" && len(origin.References) == 0 && len(origin.Settings) == 0 {
		return ""
	}
	raw, err := json.Marshal(origin)
	if err != nil {
		return ""
	}
	return string(raw)
}

func parseStorageOrigin(raw string) storageOrigin {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return storageOrigin{}
	}
	var origin storageOrigin
	if json.Unmarshal([]byte(raw), &origin) != nil {
		return storageOrigin{}
	}
	return origin
}

func objectFileName(objectKey string) string {
	name := strings.TrimSpace(objectKey)
	if i := strings.LastIndex(name, "/"); i >= 0 {
		name = name[i+1:]
	}
	return name
}

func snapshotOriginSettings(meta map[string]any) map[string]any {
	skip := map[string]struct{}{
		"content": {}, "storageKey": {}, "status": {}, "errorDetails": {}, "progress": {}, "startedAt": {},
		"imageTaskId": {}, "imageTaskResultId": {}, "audioTaskId": {}, "audioTaskResultId": {},
		"videoTaskId": {}, "videoTaskVideoId": {}, "groupId": {}, "composerContent": {},
		"firstFrameNodeId": {}, "lastFrameNodeId": {}, "klingImageNodeIds": {}, "klingMultiPrompt": {},
		"klingElementList": {}, "mimoVoiceCloneAudioNodeId": {}, "references": {}, "primaryImageId": {},
		"batchChildIds": {}, "batchRootId": {}, "isBatchRoot": {}, "imageBatchExpanded": {},
		"batchUsesReferenceImages": {}, "directorProject": {},
	}
	settings := map[string]any{}
	for key, value := range meta {
		if _, exists := skip[key]; exists {
			continue
		}
		settings[key] = value
	}
	if len(settings) == 0 {
		return nil
	}
	return settings
}

func jsonInt(value any) int {
	switch item := value.(type) {
	case int:
		return item
	case int64:
		return int(item)
	case float64:
		return int(item)
	case json.Number:
		n, _ := item.Int64()
		return int(n)
	default:
		return 0
	}
}
