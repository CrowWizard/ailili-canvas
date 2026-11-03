package service

import (
    "encoding/json"
    "time"

    "github.com/CrowWizard/canvas/model"
    "github.com/CrowWizard/canvas/repository"
)

// 媒体克隆只保存独立结果，不创建供应商任务或重新生成。
func showcaseWorkbenchPayload(work model.ShowcaseWork, id string, object model.StorageObject, at string) (json.RawMessage, error) {
    created, err := time.Parse(time.RFC3339Nano, at)
    if err != nil { return nil, err }
    media := map[string]any{
        "id": id, "storageKey": "server:" + object.ID, "width": object.Width,
        "height": object.Height, "bytes": object.Bytes, "mimeType": object.MimeType, "durationMs": 0,
    }
    record := map[string]any{
        "id": id, "createdAt": created.UnixMilli(), "time": at, "title": work.Title,
        "prompt": "", "model": "", "config": map[string]any{}, "status": "成功",
        "references": []any{}, "durationMs": 0, "showcaseWorkId": work.ID,
    }
    url := "/api/files/" + object.ID + "/content"
    switch work.Type {
    case "image":
        media["dataUrl"] = url
        record["images"], record["thumbnails"] = []any{media}, []string{url}
        record["successCount"], record["imageCount"], record["failCount"] = 1, 1, 0
        record["categoryIds"], record["errors"] = []any{}, []any{}
    case "video":
        media["url"] = url
        record["video"] = media
        record["videoReferences"], record["audioReferences"] = []any{}, []any{}
    default:
        return nil, showcaseInputError("作品不是图片或视频")
    }
    return json.Marshal(record)
}

func existingShowcaseClone(userID string, clone model.ShowcaseClone, kind string) (json.RawMessage, error) {
    if kind == "canvas" { return existingShowcaseProject(userID, clone.ProjectID) }
    raw, err := repository.GetShowcaseCloneLog(userID, clone.LogID, kind)
    if err != nil { return nil, err }
    if len(raw) == 0 { return nil, showcaseInputError("已克隆的记录已删除，不会再次扣款") }
    return raw, nil
}
