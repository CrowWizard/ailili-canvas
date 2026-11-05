package service

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"strings"
	"time"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
)

var errCanvasImageCancelled = errors.New("图片请求在派发前已停止")

type CanvasGraphImageInput struct {
	NodeID    string          `json:"nodeId"`
	RequestID string          `json:"requestId"`
	Endpoint  string          `json:"endpoint"`
	Request   json.RawMessage `json:"request"`
}

func StartCurrentUserCanvasGraphImage(ctx context.Context, projectID string, input CanvasGraphImageInput) (
	model.CanvasGenerationAttempt, error) {
	scope, err := canvasGraphScope(ctx, projectID)
	if err != nil {
		return model.CanvasGenerationAttempt{}, err
	}
	if err := canvasGraphIDs([]string{input.NodeID, input.RequestID}); err != nil {
		return model.CanvasGenerationAttempt{}, err
	}
	if err := validateCanvasGraphImageRequest(input.Endpoint, input.Request); err != nil {
		return model.CanvasGenerationAttempt{}, err
	}
	var fields struct {
		Model string `json:"model"`
	}
	if json.Unmarshal(input.Request, &fields) != nil || strings.TrimSpace(fields.Model) == "" {
		return model.CanvasGenerationAttempt{}, errors.New("缺少图片模型名称")
	}
	user, _ := UserFromContext(ctx)
	aiModel, err := ValidatePlatformModel(user, fields.Model)
	if err != nil {
		return model.CanvasGenerationAttempt{}, err
	}
	if aiModel.ModelType != model.AIModelTypeImage {
		return model.CanvasGenerationAttempt{}, errors.New("请选择图片模型")
	}
	channel, err := SelectModelChannel(aiModel.ModelID)
	if err != nil {
		return model.CanvasGenerationAttempt{}, err
	}
	body, _, err := NormalizeMediaReferenceRequest(ctx, input.Request, "application/json")
	if err != nil {
		return model.CanvasGenerationAttempt{}, err
	}
	snapshot, err := json.Marshal(struct {
		Endpoint string          `json:"endpoint"`
		Request  json.RawMessage `json:"request"`
	}{input.Endpoint, body})
	if err != nil {
		return model.CanvasGenerationAttempt{}, err
	}
	at := now()
	attempt, err := repository.CreateCanvasAttempt(model.CanvasGenerationAttempt{ID: input.RequestID,
		UserID: scope.UserID, ProjectID: scope.ProjectID, NodeID: input.NodeID, Kind: "image", Status: "queued",
		RequestJSON: string(snapshot), InputObjectIDs: collectServerStorageObjectIDs(body), CreatedAt: at, UpdatedAt: at})
	if err != nil {
		return attempt, err
	}
	go runCanvasGraphImage(user, channel, fields.Model, attempt, input.Endpoint, body)
	return attempt, nil
}

func runCanvasGraphImage(user model.AuthUser, channel model.ModelChannel, modelName string,
	attempt model.CanvasGenerationAttempt, endpoint string, body []byte) {
	ctx, cancel := context.WithTimeout(WithUser(context.Background(), user), 15*time.Minute)
	defer cancel()
	if err := SaveCanvasGenerationResult(ctx, attempt.ProjectID, attempt.ID,
		repository.CanvasAttemptResult{Status: "processing", StartedAt: now()}); err != nil {
		log.Printf("canvas image start save failed: attempt=%q", attempt.ID)
		return
	}
	request := CanvasMediaRequest{User: user, Channel: channel, Model: modelName, Endpoint: endpoint,
		Body: body, ContentType: "application/json", GenerationID: attempt.ID,
		BillingReady: func(id string) error {
			allowed, err := repository.ClaimCanvasAttemptDispatch(repository.CanvasGraphScope{
				UserID: user.ID, ProjectID: attempt.ProjectID}, attempt.ID, id, now())
			if err != nil {
				return err
			}
			if !allowed {
				return errCanvasImageCancelled
			}
			return nil
		}}
	result, err := executeCanvasGraphImage(ctx, request, ExecuteCanvasMediaRequest, UploadStorageObject)
	if err != nil {
		return
	}
	if err := SaveCanvasGenerationResult(WithUser(context.Background(), user), attempt.ProjectID,
		attempt.ID, result); err != nil {
		// 结果保存异常只保留原任务供核对，不重新派发收费请求。
		log.Printf("canvas image result save failed: attempt=%q billing=%q", attempt.ID, result.BillingID)
	}
}

func validateCanvasGraphImageRequest(endpoint string, raw json.RawMessage) error {
	if endpoint != "/images/generations" && endpoint != "/images/edits" &&
		endpoint != "/chat/completions" && endpoint != "/responses" {
		return errors.New("关系图片请求接口无效")
	}
	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil || value == nil {
		return errors.New("图片请求必须是对象")
	}
	return rejectCanvasCredentials(value)
}

func canvasGraphImageFailure(err error, billing *ModelBilling) repository.CanvasAttemptResult {
	result := repository.CanvasAttemptResult{Status: "failed", ErrorCode: "IMAGE_RESULT_UNAVAILABLE",
		ErrorMessage: "图片请求未完成，请核对已有任务与账单"}
	if errors.Is(err, errCanvasImageCancelled) {
		result.Status, result.ErrorCode, result.ErrorMessage = "cancelled", "", ""
	} else if billing != nil && billing.Charge.Status != model.BillingRefunded {
		result.Status, result.ErrorCode = "processing", "IMAGE_RESULT_UNCONFIRMED"
		result.ErrorMessage = "图片结果尚未确认，请核对原任务与账单，勿重复生成"
	}
	return result
}

func executeCanvasGraphImage(ctx context.Context, request CanvasMediaRequest,
	execute func(context.Context, CanvasMediaRequest) ([]byte, int, string, *ModelBilling, error),
	upload func(context.Context, string, string, []byte) (UploadedStorageObject, error)) (
	repository.CanvasAttemptResult, error) {
	var outputs []model.CanvasGenerationOutput
	request.ValidateImageOutput = func(candidates []string) error {
		var err error
		outputs, err = persistCanvasGraphImages(ctx, candidates, upload)
		return err
	}
	_, _, _, billing, err := execute(ctx, request)
	if errors.Is(err, repository.ErrCanvasAttemptDispatched) {
		return repository.CanvasAttemptResult{}, err
	}
	if err == nil && len(outputs) == 0 {
		err = errors.New("图片结果尚未持久化")
	}
	result := repository.CanvasAttemptResult{Status: "completed", Outputs: outputs}
	if err != nil {
		result = canvasGraphImageFailure(err, billing)
	}
	result.BillingID = billing.ID()
	return result, nil
}

// 所有文件实际解码后才上传；最终输出仍由调用方同事务提交，上传失败不返回部分成功。
func persistCanvasGraphImages(ctx context.Context, candidates []string,
	upload func(context.Context, string, string, []byte) (UploadedStorageObject, error)) (
	[]model.CanvasGenerationOutput, error) {
	if len(candidates) == 0 || upload == nil {
		return nil, errors.New("图片接口没有返回图片")
	}
	outputs := make([]model.CanvasGenerationOutput, 0, len(candidates))
	for index, candidate := range candidates {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		payload, _, err := MediaImageCandidateBytes(candidate)
		if err != nil {
			return nil, err
		}
		asset, err := validateImageOperationOutput(payload, imageOperationCapability{
			MaxPixels: 64_000_000, MaxEdge: 64_000_000,
			MimeTypes: []string{"image/png", "image/jpeg", "image/webp", "image/gif"}})
		if err != nil {
			return nil, err
		}
		extension := strings.TrimPrefix(asset.MimeType, "image/")
		if extension == "jpeg" {
			extension = "jpg"
		}
		mimeType := asset.MimeType
		object, err := upload(ctx, "canvas-image."+extension, mimeType, payload)
		if err != nil {
			return nil, err
		}
		objectID := serverStorageObjectID(object.StorageKey)
		if objectID == "" {
			return nil, errors.New("图片输出缺少服务端存储对象")
		}
		outputs = append(outputs, model.CanvasGenerationOutput{Role: "primary", Ordinal: index,
			StorageObjectID: objectID, MimeType: mimeType, Bytes: int64(len(payload)),
			Width: asset.Width, Height: asset.Height, MetadataJSON: "{}"})
	}
	return outputs, nil
}
