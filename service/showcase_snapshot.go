package service

import (
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"strings"

	"github.com/CrowWizard/canvas/model"
)

type showcaseMediaResolver func(value, kind string) (model.StorageObject, error)

// Construct the display project from scratch. Never copy arbitrary workspace,
// Flow config, metadata, task state, channel configuration or chat messages.
func sanitizeShowcaseProject(raw json.RawMessage, id, title, now string, resolve showcaseMediaResolver) (map[string]any, error) {
	var source map[string]any
	if json.Unmarshal(raw, &source) != nil { return nil, showcaseInputError("画布内容格式无效，请重新保存画布") }
	items, ok := source["nodes"].([]any)
	if !ok { return nil, showcaseInputError("画布节点格式无效，请重新保存画布") }
	nodes := make([]any, 0, len(items))
	byID := make(map[string]map[string]any, len(items))
	for _, item := range items {
		node, ok := item.(map[string]any)
		if !ok { return nil, showcaseInputError("画布包含无效节点") }
		nodeID, kind := showcaseString(node["id"]), showcaseString(node["type"])
		if nodeID == "" { return nil, showcaseInputError("画布节点缺少 ID，请重新保存") }
		if _, exists := byID[nodeID]; exists { return nil, showcaseInputError("画布存在重复节点 ID，请修正后发布") }
		switch kind {
		case "image", "panorama", "text", "config", "video", "videoCompose", "audio", "director", "group":
		default: return nil, showcaseInputError(fmt.Sprintf("节点 %s 的类型 %q 暂不支持发布，请移除或导出为媒体", nodeID, kind))
		}
		position, ok := node["position"].(map[string]any)
		if !ok || !showcaseNumber(position["x"]) || !showcaseNumber(position["y"]) || !showcasePositive(node["width"]) || !showcasePositive(node["height"]) {
			return nil, showcaseInputError(fmt.Sprintf("节点 %s 的位置或尺寸无效，请重新保存", nodeID))
		}
		clean := map[string]any{"id":nodeID, "type":kind, "title":showcaseString(node["title"]), "position":map[string]any{"x":position["x"], "y":position["y"]}, "width":node["width"], "height":node["height"]}
		metadata, _ := node["metadata"].(map[string]any)
		safe, err := sanitizeShowcaseMetadata(kind, metadata, resolve)
		if err != nil { return nil, showcaseInputError(fmt.Sprintf("节点「%s」：%s", showcaseString(node["title"]), showcaseSafeError(err))) }
		clean["metadata"] = safe
		nodes = append(nodes, clean)
		byID[nodeID] = clean
	}
	for _, node := range byID {
		if err := validateShowcaseNodeRefs(node, byID); err != nil { return nil, err }
	}
	connections := []any{}
	seen := map[string]bool{}
	if list, ok := source["connections"].([]any); ok {
		for _, item := range list {
			connection, ok := item.(map[string]any)
			if !ok { return nil, showcaseInputError("画布包含无效连线") }
			edgeID, from, to := showcaseString(connection["id"]), showcaseString(connection["fromNodeId"]), showcaseString(connection["toNodeId"])
			if edgeID == "" || seen[edgeID] || byID[from] == nil || byID[to] == nil || from == to { return nil, showcaseInputError("画布连线包含重复 ID 或失效节点引用，请修正后发布") }
			seen[edgeID] = true
			connections = append(connections, map[string]any{"id":edgeID,"fromNodeId":from,"toNodeId":to})
		}
	} else if source["connections"] != nil { return nil, showcaseInputError("画布连线格式无效") }
	background := showcaseString(source["backgroundMode"])
	if background != "dots" && background != "lines" && background != "blank" { background = "dots" }
	project := map[string]any{"id":id,"title":title,"createdAt":now,"updatedAt":now,"nodes":nodes,"connections":connections,"chatSessions":[]any{},"activeChatId":nil,"agentConfig":nil,"autoTitlePending":false,"backgroundMode":background,"showImageInfo":false,"viewport":map[string]any{"x":0,"y":0,"k":1},"sidePanel":map[string]any{"open":false,"width":260},"agentPanel":map[string]any{"open":false,"width":390},"cover":map[string]any{"mode":"canvas"}}
	if viewport, ok := source["viewport"].(map[string]any); ok && showcaseNumber(viewport["x"]) && showcaseNumber(viewport["y"]) && showcasePositive(viewport["k"]) {
		project["viewport"] = map[string]any{"x":viewport["x"],"y":viewport["y"],"k":viewport["k"]}
	}
	if show, ok := source["showImageInfo"].(bool); ok { project["showImageInfo"] = show }
	for _, item := range nodes {
		node := item.(map[string]any)
		metadata := node["metadata"].(map[string]any)
		if (node["type"] == "image" || node["type"] == "panorama") && showcaseString(metadata["storageKey"]) != "" {
			project["cover"] = map[string]any{"mode":"image","nodeId":node["id"]}
			break
		}
	}
	if cover, ok := source["cover"].(map[string]any); ok {
		if cover["mode"] == "canvas" { project["cover"] = map[string]any{"mode":"canvas"} }
		if node := byID[showcaseString(cover["nodeId"])]; cover["mode"] == "image" && node != nil && (node["type"] == "image" || node["type"] == "panorama") {
			project["cover"] = map[string]any{"mode":"image","nodeId":node["id"]}
		}
	}
	return project, nil
}

func sanitizeShowcaseMetadata(kind string, source map[string]any, resolve showcaseMediaResolver) (map[string]any, error) {
	clean := map[string]any{}
	copyShowcaseScalars(clean, source, []string{"groupId", "groupKind", "sequenceOutputId", "sequenceComposeId", "sequenceGroupId", "sequencePrompt", "grokSplitMode", "composerContent", "prompt", "generationMode", "generationType", "model", "size", "quality", "seconds", "vquality", "mode", "negativePrompt", "generateAudio", "characterOrientation", "watermark", "audioVoice", "audioFormat", "audioSpeed", "audioInstructions", "grokTtsVoice", "grokTtsLanguage", "grokTtsFormat", "grokTtsSpeed", "glmTtsVoice", "glmTtsFormat", "glmTtsSpeed", "mimoTtsVoice", "mimoTtsFormat", "mimoVoiceDesignPrompt", "geminiTtsVoice", "mimoVoiceCloneAudioNodeId", "batchRootId", "primaryImageId", "composeOutputNodeId", "firstFrameNodeId", "lastFrameNodeId", "multiShot", "shotType", "panoramaSourcePrompt", "panoramaFinalPrompt", "panoramaProjection"}, []string{"fontSize", "count", "grokSplitCount", "naturalWidth", "naturalHeight", "durationMs"}, []string{"sequenceOutput", "sequenceExpanded", "excludeUpstreamText", "freeResize", "isBatchRoot", "batchUsesReferenceImages", "imageBatchExpanded", "imageGroup"})
	for _, key := range []string{"sequenceShotIds", "batchChildIds", "composeSourceIds", "composeSourceOrder", "klingImageNodeIds"} {
		if source[key] != nil { list, err := showcaseStringList(source[key]); if err != nil { return nil, err }; clean[key] = list }
	}
	if kind == "text" || kind == "config" || kind == "group" || kind == "director" {
		if content, ok := source["content"].(string); ok { clean["content"] = content }
	} else {
		mediaKind := kind
		if kind == "panorama" { mediaKind = "image" }
		if kind == "videoCompose" { mediaKind = "video" }
		key, content := showcaseString(source["storageKey"]), showcaseString(source["content"])
		if key != "" || content != "" {
			object, err := showcaseResolvePair(key, content, mediaKind, resolve)
			if err != nil { return nil, err }
			clean["storageKey"] = "server:"+object.ID
			clean["content"] = "/api/files/"+url.PathEscape(object.ID)+"/content"
			clean["mimeType"], clean["bytes"] = object.MimeType, object.Bytes
			if object.Width > 0 { clean["naturalWidth"] = object.Width }; if object.Height > 0 { clean["naturalHeight"] = object.Height }
			clean["status"] = "success"
		}
	}
	if thumbnail := showcaseString(source["thumbnailUrl"]); thumbnail != "" {
		// A derived local/external thumbnail is a disposable rendering cache,
		// not authoritative media. Retain only independently copied server images.
		if id, err := showcaseMediaID(thumbnail); err == nil {
			object, err := resolve("server:"+id, "image")
			if err != nil { return nil, err }
			clean["thumbnailUrl"] = "/api/files/"+url.PathEscape(object.ID)+"/content"
		}
	}
	if key := showcaseString(source["composeOutputStorageKey"]); key != "" {
		object, err := resolve(key, "video")
		if err != nil { return nil, err }
		clean["composeOutputStorageKey"] = "server:"+object.ID
	}
	if source["references"] != nil {
		refs, err := showcaseStringList(source["references"])
		if err != nil { return nil, err }
		values := make([]any, 0, len(refs))
		for _, value := range refs {
			object, err := resolve(value.(string), "image")
			if err != nil { return nil, err }
			values = append(values, "/api/files/"+url.PathEscape(object.ID)+"/content")
		}
		clean["references"] = values
	}
	if camera, ok := source["cameraControl"].(map[string]any); ok {
		safe := map[string]any{}
		copyShowcaseScalars(safe, camera, []string{"camera", "lens"}, []string{"focalLength", "aperture"}, []string{"enabled"})
		clean["cameraControl"] = safe
	}
	for _, key := range []string{"klingMultiPrompt", "klingElementList"} {
		if source[key] == nil { continue }
		list, ok := source[key].([]any)
		if !ok { return nil, showcaseInputError("视频参考配置格式无效") }
		safe := make([]any, 0, len(list))
		for _, item := range list {
			entry, ok := item.(map[string]any)
			if !ok { return nil, showcaseInputError("视频参考配置格式无效") }
			value := map[string]any{}
			if key == "klingMultiPrompt" { copyShowcaseScalars(value, entry, []string{"textNodeId", "duration"}, nil, nil) } else {
				copyShowcaseScalars(value, entry, []string{"name", "description"}, nil, nil)
				if entry["nodeIds"] != nil { refs, err := showcaseStringList(entry["nodeIds"]); if err != nil { return nil, err }; value["nodeIds"] = refs }
			}
			safe = append(safe, value)
		}
		clean[key] = safe
	}
	if kind == "director" && source["directorProject"] != nil {
		project, err := sanitizeShowcaseDirector(source["directorProject"], resolve)
		if err != nil { return nil, err }
		clean["directorProject"] = project
	}
	return clean, nil
}

func showcaseResolvePair(key, content, kind string, resolve showcaseMediaResolver) (model.StorageObject, error) {
	if key == "" { return resolve(content, kind) }
	object, err := resolve(key, kind)
	if err != nil { return model.StorageObject{}, err }
	// Existing persisted projects can retain a transient thumbnail/content URL
	// alongside authoritative server storageKey. Never export that transient URL.
	// A second server reference, however, must not smuggle a different object.
	if content != "" {
		if id, err := showcaseMediaID(content); err == nil && id != object.ID { return model.StorageObject{}, showcaseInputError("媒体地址与 storageKey 不一致，请重新保存或上传媒体") }
	}
	return object, nil
}

func validateShowcaseNodeRefs(node map[string]any, nodes map[string]map[string]any) error {
	metadata := node["metadata"].(map[string]any)
	validate := func(id string) error {
		if id != "" && nodes[id] == nil { return showcaseInputError(fmt.Sprintf("节点「%s」引用了已移除的节点 %s，请修正后发布", showcaseString(node["title"]), id)) }
		return nil
	}
	for _, key := range []string{"groupId", "sequenceOutputId", "sequenceComposeId", "sequenceGroupId", "mimoVoiceCloneAudioNodeId", "batchRootId", "primaryImageId", "composeOutputNodeId", "firstFrameNodeId", "lastFrameNodeId"} {
		if err := validate(showcaseString(metadata[key])); err != nil { return err }
	}
	for _, key := range []string{"sequenceShotIds", "batchChildIds", "composeSourceIds", "composeSourceOrder", "klingImageNodeIds"} {
		if values, ok := metadata[key].([]any); ok { for _, value := range values { if err := validate(value.(string)); err != nil { return err } } }
	}
	if entries, ok := metadata["klingMultiPrompt"].([]any); ok { for _, entry := range entries { if err := validate(showcaseString(entry.(map[string]any)["textNodeId"])); err != nil { return err } } }
	if entries, ok := metadata["klingElementList"].([]any); ok { for _, entry := range entries { if refs, ok := entry.(map[string]any)["nodeIds"].([]any); ok { for _, ref := range refs { if err := validate(ref.(string)); err != nil { return err } } } } }
	return nil
}

func copyShowcaseScalars(target, source map[string]any, text, numeric, boolean []string) {
	for _, key := range text { if value, ok := source[key].(string); ok { target[key] = value } }
	for _, key := range numeric { if showcaseNumber(source[key]) { target[key] = source[key] } }
	for _, key := range boolean { if value, ok := source[key].(bool); ok { target[key] = value } }
}

func showcaseString(value any) string { text, _ := value.(string); return text }
func showcaseNumber(value any) bool { number, ok := value.(float64); return ok && !math.IsNaN(number) && !math.IsInf(number, 0) }
func showcasePositive(value any) bool { return showcaseNumber(value) && value.(float64) > 0 }

func showcaseStringList(value any) ([]any, error) {
	list, ok := value.([]any)
	if !ok { return nil, showcaseInputError("节点引用列表格式无效") }
	clean := make([]any, 0, len(list))
	for _, item := range list { text, ok := item.(string); if !ok { return nil, showcaseInputError("节点引用列表格式无效") }; clean = append(clean, text) }
	return clean, nil
}

func showcaseSafeError(err error) string {
	if safe, ok := err.(interface{ SafeMessage() string }); ok { return safe.SafeMessage() }
	if err == ErrMediaForbidden { return "包含不属于当前账号的媒体，请使用自己的服务器媒体" }
	return "媒体校验失败，请重新上传或保存后发布"
}

func firstShowcaseImage(project map[string]any) string {
	for _, item := range project["nodes"].([]any) {
		node := item.(map[string]any)
		if node["type"] == "image" || node["type"] == "panorama" {
			if id := serverStorageObjectID(showcaseString(node["metadata"].(map[string]any)["storageKey"])); id != "" { return id }
		}
	}
	return ""
}

// This traverses only a snapshot already constructed by the allowlist above.
// Public output never contains server storage keys or source Flow identities.
func remapShowcaseMedia(value any, remap map[string]string, public bool, workID string) any {
	switch item := value.(type) {
	case map[string]any:
		for key, child := range item {
			if public && (key == "storageKey" || key == "composeOutputStorageKey") { delete(item, key); continue }
			item[key] = remapShowcaseMedia(child, remap, public, workID)
		}
	case []any:
		for i, child := range item { item[i] = remapShowcaseMedia(child, remap, public, workID) }
	case string:
		id := serverStorageObjectID(item)
		isKey := id != ""
		if id == "" && strings.HasPrefix(item, "/api/files/") && strings.HasSuffix(item, "/content") { id = strings.TrimSuffix(strings.TrimPrefix(item, "/api/files/"), "/content") }
		if id == "" { return item }
		if public { return showcaseFileURL(workID, id) }
		if target := remap[id]; target != "" { if isKey { return "server:"+target }; return "/api/files/"+url.PathEscape(target)+"/content" }
	}
	return value
}
