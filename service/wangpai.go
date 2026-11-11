package service

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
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

// WangpaiTransformGeneration 把 generation 包装转成通用视频任务载荷；只按 generation.status 判定，done 且有 resultUrl 才算完成。
func WangpaiTransformGeneration(payload []byte) ([]byte, bool) {
	var root struct {
		Generation *struct {
			ID           string `json:"id"`
			Status       string `json:"status"`
			Progress     int    `json:"progress"`
			ResultURL    string `json:"resultUrl"`
			Error        string `json:"error"`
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
