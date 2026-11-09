package service

import (
"context"
"encoding/base64"
"encoding/json"
"errors"
"fmt"
"mime"
"strings"

"github.com/CrowWizard/canvas/model"
)

const ModelChannelProtocolWangpai = "wangpai"

// IsWangpaiChannel 判断渠道是否使用王牌 AI 的 modelId + inputs 生成协议。
func IsWangpaiChannel(channel model.ModelChannel) bool {
return strings.EqualFold(strings.TrimSpace(channel.Protocol), ModelChannelProtocolWangpai)
}

// wangpaiStoreDataURL 把 base64 参考素材转存到站内存储，返回上游可访问的地址，避免内联超大请求体。
func wangpaiStoreDataURL(ctx context.Context, value string) (string, error) {
head, encoded, ok := strings.Cut(value, ",")
if !ok || !strings.Contains(head, ";base64") {
return "", errors.New("参考素材 data URL 格式无效")
}
mimeType := strings.TrimPrefix(strings.SplitN(head, ";", 2)[0], "data:")
data, err := base64.StdEncoding.DecodeString(encoded)
if err != nil || len(data) == 0 {
return "", errors.New("参考素材 Base64 无效")
}
ext := ""
if exts, _ := mime.ExtensionsByType(mimeType); len(exts) > 0 {
ext = exts[0]
}
uploaded, err := UploadStorageObject(ctx, "reference"+ext, mimeType, data)
if err != nil {
return "", err
}
access, err := IssueStorageObjectAccess(ctx, uploaded.ID, MediaPurposeUpstream)
return access.URL, err
}

// WangpaiVideoBody 把平台视频请求转成王牌协议的 modelId + 扁平 inputs；model 此时已是上游 wp_ 模型 ID。
func WangpaiVideoBody(ctx context.Context, body []byte, contentType string) ([]byte, string, error) {
var req struct {
Model string `json:"model"`
Prompt string `json:"prompt"`
Seconds any `json:"seconds"`
Metadata struct {
Input struct {
Media []struct {
Type string `json:"type"`
URL string `json:"url"`
} `json:"media"`
} `json:"input"`
Parameters map[string]any `json:"parameters"`
} `json:"metadata"`
}
if json.Unmarshal(body, &req) != nil {
return body, contentType, errors.New("视频请求必须是 JSON 对象")
}
if !strings.HasPrefix(req.Model, "wp_") {
return body, contentType, errors.New("王牌渠道的上游模型必须是 wp_ 开头的 modelId")
}
inputs := map[string]any{}
if req.Prompt != "" {
inputs["prompt"] = req.Prompt
}
if req.Seconds != nil {
inputs["duration"] = fmt.Sprint(req.Seconds)
}
if ratio := strings.TrimSpace(fmt.Sprint(req.Metadata.Parameters["ratio"])); ratio != "" && ratio != "<nil>" {
inputs["aspect_ratio"] = ratio
}
if res := strings.TrimSpace(fmt.Sprint(req.Metadata.Parameters["resolution"])); res != "" && res != "<nil>" {
inputs["resolution"] = strings.ToLower(res)
}
images := 0
for _, media := range req.Metadata.Input.Media {
link := strings.TrimSpace(media.URL)
if strings.HasPrefix(link, "data:") {
var err error
if link, err = wangpaiStoreDataURL(ctx, link); err != nil {
return body, contentType, err
}
}
kind := strings.ToLower(media.Type)
switch {
case strings.Contains(kind, "video"):
inputs["video_url"] = link
case strings.Contains(kind, "audio"):
inputs["audio_url"] = link
default:
images++
if images == 1 {
inputs["image_url"] = link
} else {
inputs[fmt.Sprintf("image_url_%d", images)] = link
}
}
}
encoded, err := json.Marshal(map[string]any{"modelId": req.Model, "inputs": inputs})
return encoded, "application/json", err
}

// WangpaiTransformGeneration 把 generation 包装转成通用视频任务载荷；只按 generation.status 判定，done 且有 resultUrl 才算完成。
func WangpaiTransformGeneration(payload []byte) ([]byte, bool) {
var root struct {
Generation *struct {
ID string `json:"id"`
Status string `json:"status"`
Progress int `json:"progress"`
ResultURL string `json:"resultUrl"`
Error string `json:"error"`
ErrorMessage string `json:"errorMessage"`
} `json:"generation"`
}
if json.Unmarshal(payload, &root) != nil || root.Generation == nil {
return nil, false
}
g := root.Generation
status, message := "processing", ""
switch strings.ToLower(strings.TrimSpace(g.Status)) {
case "done":
if g.ResultURL != "" {
status = "completed"
}
case "failed":
status = "failed"
message = MediaFirstNonEmpty(g.ErrorMessage, g.Error, "视频任务生成失败")
}
out, err := json.Marshal(map[string]any{"id": g.ID, "task_id": g.ID, "status": status, "progress": g.Progress, "video_url": g.ResultURL, "error": message})
return out, err == nil
}
