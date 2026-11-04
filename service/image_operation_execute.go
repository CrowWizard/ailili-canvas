package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"mime/multipart"
	"net/textproto"
	"strings"
	"time"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
)

func imageOperationRequest(ctx context.Context, op model.ImageOperation, channel model.ModelChannel) ([]byte, string, string, error) {
	spec := op.Spec
	source, _, sourceBytes, err := readImageOperationAsset(ctx, spec.Source.StorageKey)
	if err != nil {
		return nil, "", "", err
	}
	if source != spec.Source {
		return nil, "", "", errors.New("冻结源资产内容规格已改变")
	}
	if op.Kind == "enhance" {
		job := agentMediaJob{channel: channel, config: map[string]any{"model": spec.Model, "quality": "auto", "size": fmt.Sprintf("%d:%d", source.Width, source.Height)}}
		reference := agentMediaReference{kind: "image", value: "data:" + source.MimeType + ";base64," + base64.StdEncoding.EncodeToString(sourceBytes)}
		endpoint, payload, body, contentType, err := job.imageRequest(ctx, spec.Prompt, spec.Prompt, "", []agentMediaReference{reference})
		if err == nil && payload != nil {
			body, err = json.Marshal(payload)
		}
		return body, contentType, endpoint, err
	}
	var buffer bytes.Buffer
	writer := multipart.NewWriter(&buffer)
	if err := writer.WriteField("model", spec.Model); err != nil {
		return nil, "", "", err
	}
	if err := writer.WriteField("prompt", spec.Prompt); err != nil {
		return nil, "", "", err
	}
	if err := writer.WriteField("n", "1"); err != nil {
		return nil, "", "", err
	}
	sourceName := "source"
	sourceMimeType := spec.Source.MimeType
	if spec.Source.MimeType == "image/png" {
		sourceName += ".png"
	} else if spec.Source.MimeType == "image/jpeg" {
		sourceName += ".jpg"
	} else {
		sourceName += ".webp"
	}
	var maskBytes []byte
	references := []struct {
		raw      []byte
		mimeType string
	}{}
	for _, input := range spec.Inputs {
		asset, decoded, raw, err := readImageOperationAsset(ctx, input.StorageKey)
		if err != nil {
			return nil, "", "", err
		}
		if asset != input.ImageOperationAsset {
			return nil, "", "", errors.New("冻结附加输入规格已改变")
		}
		switch input.Role {
		case "source_png":
			sourceBytes = raw
			sourceName = "source.png"
			sourceMimeType = "image/png"
		case "mask":
			maskBytes, err = imageOperationNativeMask(decoded)
			if err != nil {
				return nil, "", "", err
			}
		case "reference":
			references = append(references, struct {
				raw      []byte
				mimeType string
			}{raw: raw, mimeType: input.MimeType})
		}
	}
	writeFile := func(field, name, mimeType string, data []byte) error {
		header := make(textproto.MIMEHeader)
		header.Set("Content-Disposition", mime.FormatMediaType("form-data", map[string]string{"name": field, "filename": name}))
		header.Set("Content-Type", mimeType)
		part, err := writer.CreatePart(header)
		if err != nil {
			return err
		}
		_, err = part.Write(data)
		return err
	}
	sourceField := "image"
	if len(references) > 0 {
		sourceField = "image[]"
	}
	if err := writeFile(sourceField, sourceName, sourceMimeType, sourceBytes); err != nil {
		return nil, "", "", err
	}
	if op.Kind == "element_edit" {
		if spec.Adapter != "openai-mask-edit" || len(maskBytes) == 0 {
			return nil, "", "", errors.New("该模型缺少原生独立蒙版能力")
		}
		if err := writeFile("mask", "mask.png", "image/png", maskBytes); err != nil {
			return nil, "", "", err
		}
	}
	for _, reference := range references {
		if err := writeFile(sourceField, "lighting-reference."+strings.TrimPrefix(reference.mimeType, "image/"), reference.mimeType, reference.raw); err != nil {
			return nil, "", "", err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, "", "", err
	}
	return buffer.Bytes(), writer.FormDataContentType(), "/images/edits", nil
}
func runImageOperationTask(user model.AuthUser, op model.ImageOperation, task model.CanvasImageTask) {
	ctx, cancel := context.WithTimeout(WithUser(context.Background(), user), 15*time.Minute)
	defer cancel()
	started := time.Now()
	providerStarted := false
	fail := func(err error) {
		if !providerStarted {
			SaveAICallLog(AICallLogInput{UserID: user.ID, UserDisplayName: firstNonEmpty(user.DisplayName, user.Username), Endpoint: "/images/edits", Method: "POST", Model: op.Spec.Model, ChannelID: op.Spec.ChannelID, DurationMs: time.Since(started).Milliseconds(), RequestBody: fmt.Sprintf(`{"imageOperationId":%q}`, op.ID), Error: err.Error(), Metadata: `{"phase":"image_operation_prepare","upstreamRequestSent":false}`})
		}
		task.Status = "failed"
		task.CompletedAt = now()
		task.Error = err.Error()
		task.ErrorDetail = task.Error
		op.Status = "failed"
		op.CompletedAt = task.CompletedAt
		op.ErrorCode = "IMAGE_TASK_FAILED"
		op.ErrorMessage = task.Error
		_ = repository.SaveImageOperationTask(op, task)
	}
	task.Status = "processing"
	task.Progress = 10
	task.StartedAt = now()
	op.Status = "processing"
	op.StartedAt = task.StartedAt
	if err := repository.SaveImageOperationTask(op, task); err != nil {
		return
	}
	capability, channel, err := imageOperationModel(user, op.Spec.Model, op.Spec.ChannelID, op.Kind)
	if err != nil {
		fail(err)
		return
	}
	if capability.Adapter != op.Spec.Adapter {
		fail(errors.New("已冻结模型适配器被修改，未提交收费请求"))
		return
	}
	body, contentType, endpoint, err := imageOperationRequest(ctx, op, channel)
	if err != nil {
		fail(err)
		return
	}
	var uploaded UploadedStorageObject
	var resultAsset model.ImageOperationAsset
	validate := func(urls []string) error {
		if len(urls) != 1 {
			return errors.New("图片操作必须返回且只返回一张真实图片")
		}
		raw, _, err := MediaImageCandidateBytes(urls[0])
		if err != nil {
			return err
		}
		resultAsset, err = validateImageOperationOutput(raw, capability)
		if err != nil {
			return err
		}
		uploaded, err = UploadStorageObject(ctx, "canvas-image-operation", resultAsset.MimeType, raw)
		if err != nil {
			return err
		}
		resultAsset.StorageKey = uploaded.StorageKey
		return nil
	}
	providerStarted = true
	_, _, _, _, err = ExecuteCanvasMediaRequest(ctx, CanvasMediaRequest{User: user, Channel: channel, Model: op.Spec.Model, Endpoint: endpoint, Body: body, ContentType: contentType, ValidateImageOutput: validate})
	if err != nil {
		fail(err)
		if uploaded.ID != "" {
			_ = releaseUnreferencedStorageObjects(ctx, user.ID, []string{uploaded.ID})
		}
		return
	}
	task.Status = "completed"
	task.Progress = 100
	task.CompletedAt = now()
	task.ImageURL = uploaded.URL
	task.ImageURLs = []string{uploaded.URL}
	task.StorageKey = uploaded.StorageKey
	task.MimeType = resultAsset.MimeType
	task.Width = resultAsset.Width
	task.Height = resultAsset.Height
	task.Bytes = uploaded.Bytes
	task.ResponseBody = "[validated image persisted to server storage]"
	op.Status = "completed"
	op.CompletedAt = task.CompletedAt
	op.Results = []model.ImageOperationResult{{ImageOperationAsset: resultAsset, URL: uploaded.URL, NodeID: task.NodeID}}
	if err := repository.SaveImageOperationTask(op, task); err != nil {
		_ = releaseUnreferencedStorageObjects(ctx, user.ID, []string{uploaded.ID})
		return
	}
	syncImageOperationStorageOrigins(op)
}
