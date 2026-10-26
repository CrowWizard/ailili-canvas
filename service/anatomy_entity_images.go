package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"strings"

	"golang.org/x/image/draw"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
)

const anatomyEntityImageMaxBytes = 256 << 10

func newAnatomyEntityImageGenerator(ctx context.Context) (func(context.Context, anatomyEntity) (string, error), string, error) {
	user, ok := UserFromContext(ctx)
	if !ok || strings.TrimSpace(user.ID) == "" || user.Role == model.UserRoleGuest {
		return nil, "", errors.New("请先登录")
	}

	modelID, isDefault, err := repository.GetUserDefaultModelID(ctx, user.ID, model.AIModelTypeImage)
	if err != nil {
		return nil, "", err
	}
	if !isDefault {
		settings, settingsErr := repository.GetSettings()
		if settingsErr != nil {
			return nil, "", settingsErr
		}
		modelID = normalizeSettings(settings).Public.ModelChannel.DefaultImageModel
	}
	modelID = strings.TrimSpace(modelID)
	if modelID == "" {
		return nil, "", errors.New("未配置默认图片模型")
	}
	aiModel, err := ValidatePlatformModel(user, modelID)
	if err != nil {
		return nil, "", err
	}
	if aiModel.ModelType != model.AIModelTypeImage {
		return nil, "", errors.New("默认模型不是图片模型")
	}
	channel, err := SelectModelChannel(modelID)
	if err != nil {
		return nil, "", err
	}
	job := agentMediaJob{kind: "image", channel: channel, config: map[string]any{"model": modelID, "quality": "low", "size": "512x512"}}

	generate := func(generateCtx context.Context, entity anatomyEntity) (string, error) {
		name, description := strings.TrimSpace(entity.Name), strings.TrimSpace(entity.Prompt)
		if name == "" || description == "" {
			return "", errors.New("实体描述为空")
		}
		prompt := "Create one isolated component sprite for later SVG assembly. Show only this single object, centered and fully visible, with no scene, environment, ground, other objects, or people unless the component itself is a person. Use a consistent isometric camera view, pure white background, and soft studio lighting. No text, letters, labels, arrows, lines, or connectors. Component: " + name + ". " + description
		endpoint, payload, body, contentType, err := job.imageRequest(generateCtx, prompt, prompt, "", nil)
		if err != nil {
			return "", err
		}
		if payload != nil {
			body, err = json.Marshal(payload)
			if err != nil {
				return "", err
			}
		}
		validate := func(urls []string) error {
			if len(urls) != 1 {
				return errors.New("实体图片生成必须返回且只返回一张图片")
			}
			return nil
		}
		response, _, responseType, _, err := ExecuteCanvasMediaRequest(generateCtx, CanvasMediaRequest{
			User: user, Channel: channel, Model: modelID, Endpoint: endpoint, Body: body, ContentType: contentType, ValidateImageOutput: validate, GenerationID: agentGenerationID(generateCtx),
		})
		if err != nil {
			return "", err
		}
		urls, _, _, err := MediaImageURLsFromAIResponse(response, responseType, true, endpoint == "/chat/completions")
		if err != nil {
			return "", err
		}
		if len(urls) != 1 {
			return "", errors.New("实体图片生成必须返回且只返回一张图片")
		}
		raw, _, err := anatomyEntityImageBytes(generateCtx, urls[0])
		if err != nil {
			return "", err
		}
		encoded, mimeType, err := anatomyEntityNormalizeImage(raw)
		if err != nil {
			return "", err
		}
		return "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(encoded), nil
	}
	return generate, modelID, nil
}

func anatomyEntityImageBytes(ctx context.Context, candidate string) ([]byte, string, error) {
	if strings.HasPrefix(candidate, "data:image/") || (!strings.HasPrefix(candidate, "http://") && !strings.HasPrefix(candidate, "https://")) {
		if len(candidate) > 44<<20 {
			return nil, "", errors.New("实体图片文件超出限制")
		}
		data, mimeType, err := MediaImageCandidateBytes(candidate)
		if err != nil || len(data) > 32<<20 {
			return nil, "", errors.New("实体图片数据无效")
		}
		return data, mimeType, nil
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, candidate, nil)
	if err != nil {
		return nil, "", errors.New("实体图片地址无效")
	}
	response, err := SafeProxyHTTPClient().Do(request)
	if err != nil {
		return nil, "", errors.New("实体图片下载失败")
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return nil, "", fmt.Errorf("实体图片下载失败: HTTP %d", response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, 32<<20+1))
	if err != nil || len(data) > 32<<20 {
		return nil, "", errors.New("实体图片文件超出限制或读取失败")
	}
	return data, response.Header.Get("Content-Type"), nil
}

func anatomyEntityNormalizeImage(raw []byte) ([]byte, string, error) {
	config, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || config.Width <= 0 || config.Height <= 0 || int64(config.Width)*int64(config.Height) > 64_000_000 {
		return nil, "", errors.New("实体图片无法解码或像素超出限制")
	}
	decoded, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, "", errors.New("实体图片解码失败")
	}
	width, height := decoded.Bounds().Dx(), decoded.Bounds().Dy()
	if width > 512 || height > 512 {
		ratio := 512.0 / float64(max(width, height))
		width, height = max(1, int(float64(width)*ratio)), max(1, int(float64(height)*ratio))
	}
	resized := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Draw(resized, resized.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.CatmullRom.Scale(resized, resized.Bounds(), decoded, decoded.Bounds(), draw.Over, nil)
	var output bytes.Buffer
	if err := png.Encode(&output, resized); err == nil && output.Len() <= anatomyEntityImageMaxBytes {
		return output.Bytes(), "image/png", nil
	}
	for quality := 90; quality >= 35; quality -= 5 {
		output.Reset()
		if err := jpeg.Encode(&output, resized, &jpeg.Options{Quality: quality}); err != nil {
			return nil, "", errors.New("实体图片编码失败")
		}
		if output.Len() <= anatomyEntityImageMaxBytes {
			return output.Bytes(), "image/jpeg", nil
		}
	}
	return nil, "", errors.New("实体图片编码后超出大小限制")
}
