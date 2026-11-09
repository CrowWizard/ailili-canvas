package service

import (
	"encoding/json"
	"net/url"
	"strings"

	"github.com/CrowWizard/canvas/repository"
)

func jsonString(value any) string {
	text, _ := value.(string)
	return strings.TrimSpace(text)
}

type storageOriginRef = StorageOriginRef

func syncCanvasStorageOrigins(userID, projectID, raw string) {
	title, origins := canvasMediaOrigins(raw, nil, nil)
	for objectID, origin := range origins {
		_ = repository.UpdateStorageObjectOrigin(userID, objectID, projectID, origin.Prompt, firstNonEmptyString(origin.ProjectTitle, title), encodeStorageOrigin(origin))
	}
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
