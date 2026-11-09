package service

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"math"
	"mime"
	"strings"
	"time"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
)

type CanvasGraphAudioInput struct {
	NodeID    string          `json:"nodeId"`
	RequestID string          `json:"requestId"`
	Request   json.RawMessage `json:"request"`
}

var errCanvasAudioCancelled = errors.New("音频请求在派发前已停止")

func canvasGraphAudioFailure(err error, billing *ModelBilling) repository.CanvasAttemptResult {
	result := repository.CanvasAttemptResult{Status: "failed", ErrorCode: "AUDIO_RESULT_UNAVAILABLE",
		ErrorMessage: "音频请求未完成，请核对已有任务与账单"}
	if errors.Is(err, errCanvasAudioCancelled) {
		result.Status, result.ErrorCode, result.ErrorMessage = "cancelled", "", ""
	} else if billing != nil && billing.Charge.Status != model.BillingRefunded {
		result.Status, result.ErrorCode = "processing", "AUDIO_RESULT_UNCONFIRMED"
		result.ErrorMessage = "音频结果尚未确认，请核对原任务与账单，勿重复生成"
	}
	return result
}

// 受理提交后才执行供应商请求；相同 requestId 不会再次启动付费调用。
func StartCurrentUserCanvasGraphAudio(ctx context.Context, projectID string, input CanvasGraphAudioInput) (
	model.CanvasGenerationAttempt, error) {
	scope, err := canvasGraphScope(ctx, projectID)
	if err != nil {
		return model.CanvasGenerationAttempt{}, err
	}
	if err := canvasGraphIDs([]string{input.NodeID}); err != nil {
		return model.CanvasGenerationAttempt{}, err
	}
	if err := canvasGraphIDs([]string{input.RequestID}); err != nil {
		return model.CanvasGenerationAttempt{}, err
	}
	fields, err := canvasObject(input.Request)
	if err != nil {
		return model.CanvasGenerationAttempt{}, err
	}
	if err := validateCanvasAudioRequest(input.Request); err != nil {
		return model.CanvasGenerationAttempt{}, err
	}
	var modelName string
	if json.Unmarshal(fields["model"], &modelName) != nil || strings.TrimSpace(modelName) == "" {
		return model.CanvasGenerationAttempt{}, errors.New("缺少音频模型名称")
	}
	user, _ := UserFromContext(ctx)
	aiModel, err := ValidatePlatformModel(user, modelName)
	if err != nil {
		return model.CanvasGenerationAttempt{}, err
	}
	if aiModel.ModelType != model.AIModelTypeAudio {
		return model.CanvasGenerationAttempt{}, errors.New("请选择音频模型")
	}
	channel, err := SelectModelChannel(aiModel.ModelID)
	if err != nil {
		return model.CanvasGenerationAttempt{}, err
	}
	// 在受理时解析稳定引用，不持久化渠道凭据或临时签名地址。
	body, _, err := NormalizeMediaReferenceRequest(ctx, input.Request, "application/json")
	if err != nil {
		return model.CanvasGenerationAttempt{}, err
	}
	at := now()
	attempt, err := repository.CreateCanvasAttempt(model.CanvasGenerationAttempt{ID: input.RequestID,
		UserID: scope.UserID, ProjectID: scope.ProjectID, NodeID: input.NodeID, Kind: "audio", Status: "queued",
		RequestJSON: string(body), InputObjectIDs: collectServerStorageObjectIDs(body), CreatedAt: at, UpdatedAt: at})
	if err != nil {
		return attempt, err
	}
	go runCanvasGraphAudio(user, channel, modelName, attempt, body)
	return attempt, nil
}

func validateCanvasAudioRequest(raw json.RawMessage) error {
	var value map[string]any
	if json.Unmarshal(raw, &value) != nil || value == nil {
		return errors.New("音频请求无效")
	}
	return rejectCanvasCredentials(value)
}

func rejectCanvasCredentials(value any) error {
	switch item := value.(type) {
	case map[string]any:
		for key, nested := range item {
			switch strings.ToLower(strings.NewReplacer("_", "", "-", "", " ", "").Replace(key)) {
			case "apikey", "authorization", "accesstoken", "secretkey", "secretaccesskey", "password",
				"secret", "credentials", "token":
				return errors.New("生成请求不能包含凭据，请使用已配置的服务端渠道")
			}
			if err := rejectCanvasCredentials(nested); err != nil {
				return err
			}
		}
	case []any:
		for _, nested := range item {
			if err := rejectCanvasCredentials(nested); err != nil {
				return err
			}
		}
	}
	return nil
}

func runCanvasGraphAudio(user model.AuthUser, channel model.ModelChannel, modelName string,
	attempt model.CanvasGenerationAttempt, body []byte) {
	ctx, cancel := context.WithTimeout(WithUser(context.Background(), user), 15*time.Minute)
	defer cancel()
	ctx = withRequestedMediaDuration(ctx, body, "application/json")
	result := repository.CanvasAttemptResult{Status: "processing", StartedAt: now()}
	if err := SaveCanvasGenerationResult(ctx, attempt.ProjectID, attempt.ID, result); err != nil {
		log.Printf("canvas attempt start save failed: attempt=%q", attempt.ID)
		return
	}
	audio := CanvasAudioResult{}
	payload, _, responseType, billing, err := ExecuteCanvasMediaRequest(ctx, CanvasMediaRequest{
		User: user, Channel: channel, Model: modelName, Endpoint: "/audio/speech", Body: body,
		ContentType: "application/json", GenerationID: attempt.ID, AudioResult: &audio,
		BillingReady: func(id string) error {
			result.BillingID = id
			allowed, err := repository.ClaimCanvasAttemptDispatch(repository.CanvasGraphScope{
				UserID: user.ID, ProjectID: attempt.ProjectID}, attempt.ID, id, now())
			if err != nil {
				return err
			}
			if !allowed {
				return errCanvasAudioCancelled
			}
			return nil
		}})
	if errors.Is(err, repository.ErrCanvasAttemptDispatched) {
		return
	}
	result.BillingID = billing.ID()
	if err == nil && audio.StorageKey == "" {
		audio, err = persistCanvasGraphAudio(ctx, payload, responseType)
	}
	result.Status, result.Outputs = "completed", canvasGraphAudioOutputs(audio)
	if err != nil {
		result = canvasGraphAudioFailure(err, billing)
		result.BillingID = billing.ID()
	}
	if saveErr := SaveCanvasGenerationResult(WithUser(context.Background(), user), attempt.ProjectID,
		attempt.ID, result); saveErr != nil {
		// 结果写入失败不重放生成、不伪造退款，保留既有 attempt 与账单供核对。
		log.Printf("canvas attempt result save failed: attempt=%q billing=%q", attempt.ID, billing.ID())
	}
}

func persistCanvasGraphAudio(ctx context.Context, payload []byte, contentType string) (CanvasAudioResult, error) {
	playable, mediaType, duration, err := prepareCanvasGraphAudio(ctx, payload, contentType)
	if err != nil {
		return CanvasAudioResult{}, err
	}
	object, err := storeCanvasGraphAudio(withGeneratedMediaDuration(ctx, duration), playable, mediaType)
	if err != nil {
		return CanvasAudioResult{}, err
	}
	audio := CanvasAudioResult{URL: object.URL, StorageKey: object.StorageKey, MimeType: object.MimeType,
		Bytes: object.Bytes, DurationMs: duration, OriginalDurationMs: duration}
	originalType, _, _ := mime.ParseMediaType(contentType)
	if strings.EqualFold(originalType, "audio/pcm") || strings.EqualFold(originalType, "audio/L16") {
		download, err := UploadStorageObject(ctx, "canvas-audio.pcm", contentType, payload)
		if err != nil {
			return CanvasAudioResult{}, err
		}
		audio.DownloadStorageKey, audio.DownloadURL = download.StorageKey, download.URL
		audio.DownloadMimeType = contentType
	}
	return audio, nil
}

// 以实际可解码文件为准，不能把上游 MIME 或请求时长当成结果验证。
func prepareCanvasGraphAudio(ctx context.Context, payload []byte, contentType string) ([]byte, string, int64, error) {
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil || !strings.HasPrefix(mediaType, "audio/") || len(payload) == 0 {
		return nil, "", 0, errors.New("音频响应文件无效")
	}
	if strings.EqualFold(mediaType, "audio/pcm") || strings.EqualFold(mediaType, "audio/L16") {
		payload, mediaType, err = wrapCanvasMediaPCM(ctx, payload, contentType)
		if err != nil {
			return nil, "", 0, err
		}
	}
	_, _, seconds, err := probeAgentMedia(ctx, payload, false)
	if err != nil {
		return nil, "", 0, err
	}
	if math.IsNaN(seconds) || math.IsInf(seconds, 0) || seconds <= 0 {
		return nil, "", 0, errors.New("音频响应没有有效时长")
	}
	return payload, mediaType, int64(math.Round(seconds * 1000)), nil
}

func storeCanvasGraphAudio(ctx context.Context, payload []byte, mediaType string) (UploadedStorageObject, error) {
	extensions, _ := mime.ExtensionsByType(mediaType)
	extension := ".bin"
	if len(extensions) > 0 {
		extension = extensions[0]
	}
	return UploadStorageObject(ctx, "canvas-audio"+extension, mediaType, payload)
}

func canvasGraphAudioOutputs(audio CanvasAudioResult) []model.CanvasGenerationOutput {
	outputs := []model.CanvasGenerationOutput{}
	for _, item := range []struct {
		role, key, mimeType string
		bytes, duration     int64
	}{
		{"primary", audio.StorageKey, audio.MimeType, audio.Bytes, audio.DurationMs},
		{"subtitle", audio.SubtitleStorageKey, "application/json", 0, 0},
		{"download", audio.DownloadStorageKey, audio.DownloadMimeType, 0, 0},
	} {
		if item.key == "" {
			continue
		}
		metadata, _ := json.Marshal(map[string]int64{"originalDurationMs": audio.OriginalDurationMs})
		outputs = append(outputs, model.CanvasGenerationOutput{Role: item.role,
			StorageObjectID: serverStorageObjectID(item.key), MimeType: item.mimeType, Bytes: item.bytes,
			DurationMs: item.duration, MetadataJSON: string(metadata)})
	}
	return outputs
}
