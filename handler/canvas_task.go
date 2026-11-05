package handler

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"path/filepath"
	"strings"
	"time"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/service"
)

func CreateCanvasImageTask(w http.ResponseWriter, r *http.Request) {
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		Fail(w, "未登录或权限不足")
		return
	}
	body, contentType, endpoint, source, nodeID, sourceID, clientTaskID, prompt, err := readCanvasTaskAIRequest(r, "/images/generations")
	if err != nil {
		FailError(w, err)
		return
	}
	modelName := readAIModelFromBody(body, contentType)
	if strings.TrimSpace(modelName) == "" {
		Fail(w, "缺少模型名称")
		return
	}
	channel, err := service.PlatformModelChannel(user, modelName)
	if err != nil {
		log.Printf("canvas image task select channel failed: model=%s err=%v", modelName, err)
		failAIChannelSelect(w, err, "AI 接口请求失败")
		return
	}
	task, err := service.CreateCanvasImageTask(service.CanvasImageTaskCreateInput{
		UserID:          user.ID,
		UserDisplayName: firstNonEmpty(user.DisplayName, user.Username),
		Source:          source,
		SourceID:        sourceID,
		NodeID:          nodeID,
		ClientTaskID:    clientTaskID,
		Model:           modelName,
		ChannelID:       channel.ID,
		ChannelName:     channel.Name,
		Prompt:          prompt,
		GenerationType:  strings.TrimPrefix(endpoint, "/images/"),
		Endpoint:        endpoint,
		ContentType:     contentType,
		RequestBody:     summarizeAIRequest(body, contentType),
	})
	if err != nil {
		log.Printf("create canvas image task failed: user=%s err=%v", user.ID, err)
		Fail(w, "AI 接口请求失败")
		return
	}
	OK(w, service.CanvasImageTaskResponse(task))
	go runCanvasImageTask(task, user, body, contentType)
}

func GetCanvasImageTask(w http.ResponseWriter, r *http.Request, id string) {
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		Fail(w, "未登录或权限不足")
		return
	}
	task, found, err := service.GetUserCanvasImageTask(user.ID, id)
	if err != nil {
		log.Printf("read canvas image task failed: user=%s id=%s err=%v", user.ID, id, err)
		Fail(w, "AI 接口请求失败")
		return
	}
	if !found {
		writeJSONWithStatus(w, http.StatusNotFound, response{
			Code: 1,
			Data: map[string]string{"code": "IMAGE_TASK_NOT_FOUND"},
			Msg:  "图片任务不存在",
		})
		return
	}
	OK(w, service.CanvasImageTaskResponse(task))
}

func UserCanvasImageTasks(w http.ResponseWriter, r *http.Request) {
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		Fail(w, "未登录或权限不足")
		return
	}
	tasks, err := service.ListUserCanvasImageTasks(user.ID, readCanvasTaskSources(r), 100)
	if err != nil {
		log.Printf("list canvas image tasks failed: user=%s err=%v", user.ID, err)
		Fail(w, "AI 接口请求失败")
		return
	}
	OK(w, tasks)
}

func BatchCanvasImageTasks(w http.ResponseWriter, r *http.Request) {
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		Fail(w, "未登录或权限不足")
		return
	}
	var request struct {
		IDs []string `json:"ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		Fail(w, "图片任务参数无效")
		return
	}
	tasks, err := service.BatchUserCanvasImageTasks(user.ID, request.IDs)
	if err != nil {
		log.Printf("batch canvas image tasks failed: user=%s err=%v", user.ID, err)
		Fail(w, "AI 接口请求失败")
		return
	}
	OK(w, tasks)
}

func DeleteUserCanvasImageTask(w http.ResponseWriter, r *http.Request, id string) {
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		Fail(w, "未登录或权限不足")
		return
	}
	if strings.TrimSpace(id) == "" {
		Fail(w, "图片任务不存在")
		return
	}
	if err := service.DeleteUserCanvasImageTask(user.ID, id); err != nil {
		log.Printf("delete canvas image task failed: user=%s id=%s err=%v", user.ID, id, err)
		Fail(w, "AI 接口请求失败")
		return
	}
	OK(w, map[string]any{"deleted": true})
}

func DeleteUserCanvasTasks(w http.ResponseWriter, r *http.Request) {
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		Fail(w, "未登录或权限不足")
		return
	}

	var request struct {
		SourceID string   `json:"source_id"`
		NodeIDs  []string `json:"node_ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil || strings.TrimSpace(request.SourceID) == "" {
		Fail(w, "画布任务参数无效")
		return
	}

	if err := service.DeleteUserCanvasTasks(user.ID, request.SourceID, request.NodeIDs); err != nil {
		log.Printf("delete canvas tasks failed: user=%s source=%s err=%v", user.ID, request.SourceID, err)
		Fail(w, "AI 接口请求失败")
		return
	}

	OK(w, map[string]any{"deleted": true})
}

func CreateCanvasAudioTask(w http.ResponseWriter, r *http.Request) {
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		Fail(w, "未登录或权限不足")
		return
	}
	body, contentType, endpoint, _, nodeID, sourceID, clientTaskID, prompt, err := readCanvasTaskAIRequest(r, "/audio/speech")
	if err != nil {
		log.Printf("canvas audio task request invalid: user=%q err=%q", user.ID, service.SummarizeAIMediaRequest([]byte(err.Error()), "text/plain"))
		FailError(w, err)
		return
	}
	modelName := readAIModelFromBody(body, contentType)
	if strings.TrimSpace(modelName) == "" {
		log.Printf("canvas audio task request invalid: user=%q canvas=%q node=%q err=%q", user.ID, sourceID, nodeID, "缺少模型名称")
		Fail(w, "缺少模型名称")
		return
	}
	channel, err := service.PlatformModelChannel(user, modelName)
	if err != nil {
		log.Printf("canvas audio task select channel failed: user=%q canvas=%q node=%q model=%q err=%v", user.ID, sourceID, nodeID, modelName, err)
		failAIChannelSelect(w, err, "AI 接口请求失败")
		return
	}
	task, err := service.CreateCanvasAudioTask(service.CanvasAudioTaskCreateInput{
		UserID:          user.ID,
		UserDisplayName: firstNonEmpty(user.DisplayName, user.Username),
		SourceID:        sourceID,
		NodeID:          nodeID,
		ClientTaskID:    clientTaskID,
		Model:           modelName,
		ChannelID:       channel.ID,
		ChannelName:     channel.Name,
		Prompt:          prompt,
		Endpoint:        endpoint,
		ContentType:     contentType,
		RequestBody:     summarizeAIRequest(body, contentType),
	})
	if err != nil {
		log.Printf("create canvas audio task failed: user=%s err=%v", user.ID, err)
		Fail(w, "AI 接口请求失败")
		return
	}
	OK(w, service.CanvasAudioTaskResponse(task))
	go runCanvasAudioTask(task, user, body, contentType)
}

func GetCanvasAudioTask(w http.ResponseWriter, r *http.Request, id string) {
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		Fail(w, "未登录或权限不足")
		return
	}
	task, found, err := service.GetUserCanvasAudioTask(user.ID, id)
	if err != nil {
		log.Printf("read canvas audio task failed: user=%s id=%s err=%v", user.ID, id, err)
		Fail(w, "AI 接口请求失败")
		return
	}
	if !found {
		Fail(w, "音频任务不存在")
		return
	}
	OK(w, service.CanvasAudioTaskResponse(task))
}

func runCanvasImageTask(task model.CanvasImageTask, user model.AuthUser, body []byte, contentType string) {
	current := taskTime()
	task.Status = "processing"
	task.Progress = 10
	task.StartedAt = current
	task, _ = service.SaveCanvasImageTask(task)

	payload, status, responseContentType, err := executeCanvasAIRequest(user, task.Endpoint, body, contentType)
	if err != nil {
		saveFailedCanvasImageTask(task, err.Error(), err.Error())
		return
	}
	if status >= http.StatusBadRequest {
		message := readUpstreamAIErrorMessage(payload, status)
		saveFailedCanvasImageTask(task, message, string(payload))
		return
	}
	if message := readWrappedTaskError(payload); message != "" {
		saveFailedCanvasImageTask(task, message, string(payload))
		return
	}
	imageURLs, _, _, err := imageURLsFromAIResponse(payload, responseContentType, true, task.Endpoint == "/chat/completions")
	if err != nil {
		saveFailedCanvasImageTask(task, err.Error(), string(payload))
		return
	}
	imageURLs, storageKey, mimeType, bytes, width, height, err := persistCanvasImageResults(user, imageURLs)
	if err != nil {
		saveFailedCanvasImageTask(task, "图片保存到服务端失败", err.Error())
		return
	}
	task.Status = "completed"
	task.Progress = 100
	task.CompletedAt = taskTime()
	task.ResponseBody = "[image persisted to server storage]"
	task.ImageURL = imageURLs[0]
	task.ImageURLs = imageURLs
	task.StorageKey = storageKey
	task.MimeType = mimeType
	task.Bytes = bytes
	task.Width = width
	task.Height = height
	task.Error = ""
	task.ErrorDetail = ""
	_, _ = service.SaveCanvasImageTask(task)
}

func runCanvasAudioTask(task model.CanvasAudioTask, user model.AuthUser, body []byte, contentType string) {
	current := taskTime()
	task.Status = "processing"
	task.Progress = 10
	if service.IsSeedAudioModel(task.Model) {
		task.Progress = 0
	}
	task.StartedAt = current
	if _, err := service.SaveCanvasAudioTask(task); err != nil {
		log.Printf("start audio task failed: id=%s err=%v", task.ID, err)
		return
	}
	var result service.CanvasAudioResult
	payload, status, responseContentType, err := executeCanvasAIRequest(user, task.Endpoint, body, contentType, &result)
	if service.IsSeedAudioModel(task.Model) {
		task.AudioURL, task.StorageKey, task.MimeType, task.Bytes = result.URL, result.StorageKey, result.MimeType, result.Bytes
		task.DurationMs, task.OriginalDurationMs = result.DurationMs, result.OriginalDurationMs
		task.SubtitleStorageKey, task.SubtitleURL = result.SubtitleStorageKey, result.SubtitleURL
		task.DownloadStorageKey, task.DownloadURL, task.DownloadMimeType = result.DownloadStorageKey, result.DownloadURL, result.DownloadMimeType
	}
	if err != nil {
		saveFailedCanvasAudioTask(task, err.Error(), err.Error())
		return
	}
	if status >= http.StatusBadRequest {
		message := readUpstreamAIErrorMessage(payload, status)
		saveFailedCanvasAudioTask(task, message, string(payload))
		return
	}
	if message := readWrappedTaskError(payload); message != "" {
		saveFailedCanvasAudioTask(task, message, string(payload))
		return
	}
	mimeType := strings.TrimSpace(strings.Split(responseContentType, ";")[0])
	if mimeType == "" {
		mimeType = strings.TrimSpace(http.DetectContentType(payload))
	}
	if strings.Contains(mimeType, "json") {
		saveFailedCanvasAudioTask(task, "音频接口没有返回音频文件", string(payload))
		return
	}
	if task.ContentType != "" && strings.HasPrefix(task.ContentType, "audio/") {
		mimeType = task.ContentType
	}
	task.Status = "completed"
	task.Progress = 100
	task.CompletedAt = taskTime()
	task.ResponseBody = "[binary audio]"
	if !service.IsSeedAudioModel(task.Model) {
		task.AudioURL = "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(payload)
		task.StorageKey = ""
		task.MimeType = mimeType
		task.Bytes = int64(len(payload))
	}
	task.Error = ""
	task.ErrorDetail = ""
	if _, err := service.SaveCanvasAudioTask(task); err != nil {
		saveFailedCanvasAudioTask(task, "音频结果保存失败", err.Error())
	}
}

func executeCanvasAIRequest(user model.AuthUser, endpoint string, body []byte, contentType string, audioResults ...*service.CanvasAudioResult) ([]byte, int, string, error) {
	modelName := readAIModelFromBody(body, contentType)
	channel, err := service.PlatformModelChannel(user, modelName)
	if err != nil {
		service.SaveAICallLog(service.AICallLogInput{UserID: user.ID, UserDisplayName: firstNonEmpty(user.DisplayName, user.Username), Endpoint: endpoint, Method: http.MethodPost, Model: modelName, RequestBody: summarizeAIRequest(body, contentType), Error: err.Error(), Metadata: `{"phase":"channel_select","upstreamRequestSent":false}`})
		return nil, 0, "", err
	}
	ctx, cancel := context.WithTimeout(service.WithUser(context.Background(), user), 15*time.Minute)
	defer cancel()
	var audioResult *service.CanvasAudioResult
	if len(audioResults) > 0 {
		audioResult = audioResults[0]
	}
	payload, status, responseType, _, err := service.ExecuteCanvasMediaRequest(ctx, service.CanvasMediaRequest{User: user, Channel: channel, Model: modelName, Endpoint: endpoint, Body: body, ContentType: contentType, AudioResult: audioResult})
	return payload, status, responseType, err
}

func saveFailedCanvasImageTask(task model.CanvasImageTask, message string, detail string) {
	task.Status = "failed"
	task.CompletedAt = taskTime()
	task.Error = firstNonEmpty(message, "图片生成失败")
	task.ErrorDetail = detail
	_, _ = service.SaveCanvasImageTask(task)
}

func saveFailedCanvasAudioTask(task model.CanvasAudioTask, message string, detail string) {
	task.Status = "failed"
	task.CompletedAt = taskTime()
	task.Error = firstNonEmpty(message, "音频生成失败")
	task.ErrorDetail = detail
	log.Printf("canvas audio task failed: task=%q user=%q canvas=%q node=%q model=%q channel=%q endpoint=%q err=%q", task.ID, task.UserID, task.SourceID, task.NodeID, task.Model, task.ChannelID, task.Endpoint, service.SummarizeAIMediaRequest([]byte(task.Error), "text/plain"))
	if _, err := service.SaveCanvasAudioTask(task); err != nil {
		log.Printf("save failed canvas audio task failed: task=%q user=%q err=%v", task.ID, task.UserID, err)
	}
}

func readCanvasTaskAIRequest(r *http.Request, fallbackEndpoint string) ([]byte, string, string, string, string, string, string, string, error) {
	contentType := r.Header.Get("Content-Type")
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, "", "", "", "", "", "", "", err
	}
	if strings.HasPrefix(contentType, "multipart/form-data") {
		body, cleanedContentType, meta, err := stripCanvasTaskMultipartFields(raw, contentType, strings.HasPrefix(fallbackEndpoint, "/images/"))
		if err != nil {
			return nil, "", "", "", "", "", "", "", err
		}
		body, cleanedContentType, err = service.NormalizeMediaReferenceRequest(r.Context(), body, cleanedContentType)
		if err != nil {
			return nil, "", "", "", "", "", "", "", err
		}
		endpoint := firstNonEmpty(meta["_canvas_endpoint"], fallbackEndpoint)
		return body, cleanedContentType, endpoint, meta["_canvas_source"], meta["_canvas_node_id"], meta["_canvas_source_id"], meta["_canvas_task_id"], meta["_canvas_prompt"], nil
	}
	var wrapper struct {
		Endpoint     string          `json:"endpoint"`
		Source       string          `json:"source"`
		NodeID       string          `json:"nodeId"`
		SourceID     string          `json:"sourceId"`
		ClientTaskID string          `json:"clientTaskId"`
		TaskID       string          `json:"taskId"`
		Prompt       string          `json:"prompt"`
		RequestBody  json.RawMessage `json:"requestBody"`
		Request      json.RawMessage `json:"request"`
	}
	if err := json.Unmarshal(raw, &wrapper); err != nil {
		return nil, "", "", "", "", "", "", "", err
	}
	body := wrapper.RequestBody
	if len(body) == 0 {
		body = wrapper.Request
	}
	if len(body) == 0 {
		return nil, "", "", "", "", "", "", "", errors.New("任务请求体不能为空")
	}
	body, _, err = service.NormalizeMediaReferenceRequest(r.Context(), body, "application/json")
	if err != nil {
		return nil, "", "", "", "", "", "", "", err
	}
	endpoint := firstNonEmpty(wrapper.Endpoint, fallbackEndpoint)
	return body, "application/json", endpoint, wrapper.Source, wrapper.NodeID, wrapper.SourceID, firstNonEmpty(wrapper.ClientTaskID, wrapper.TaskID), wrapper.Prompt, nil
}

func stripCanvasTaskMultipartFields(raw []byte, contentType string, normalizeImages bool) ([]byte, string, map[string]string, error) {
	_, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		return nil, "", nil, err
	}
	form, err := multipart.NewReader(bytes.NewReader(raw), params["boundary"]).ReadForm(256 << 20)
	if err != nil {
		return nil, "", nil, err
	}
	defer form.RemoveAll()
	var buffer bytes.Buffer
	writer := multipart.NewWriter(&buffer)
	meta := map[string]string{}
	for key, values := range form.Value {
		if strings.HasPrefix(key, "_canvas_") {
			if len(values) > 0 {
				meta[key] = values[0]
			}
			continue
		}
		for _, value := range values {
			_ = writer.WriteField(key, value)
		}
	}
	for key, files := range form.File {
		for _, header := range files {
			if err := writeCanvasTaskMultipartFile(writer, key, header, normalizeImages); err != nil {
				_ = writer.Close()
				return nil, "", nil, err
			}
		}
	}
	if err := writer.Close(); err != nil {
		return nil, "", nil, err
	}
	return buffer.Bytes(), writer.FormDataContentType(), meta, nil
}

func writeCanvasTaskMultipartFile(writer *multipart.Writer, field string, header *multipart.FileHeader, normalizeImage bool) error {
	file, err := header.Open()
	if err != nil {
		return err
	}
	defer file.Close()
	reader := io.Reader(file)
	mimeType, extension := "", ""
	if normalizeImage {
		buffered := bufio.NewReaderSize(file, 512)
		head, _ := buffered.Peek(512)
		mimeType, extension = canvasTaskImageType(head)
		reader = buffered
	}
	var part io.Writer
	if mimeType == "" {
		part, err = writer.CreateFormFile(field, header.Filename)
	} else {
		filename := strings.TrimSuffix(header.Filename, filepath.Ext(header.Filename))
		if filename == "" {
			filename = "reference"
		}
		partHeader := make(textproto.MIMEHeader)
		partHeader.Set("Content-Disposition", mime.FormatMediaType("form-data", map[string]string{"name": field, "filename": filename + extension}))
		partHeader.Set("Content-Type", mimeType)
		part, err = writer.CreatePart(partHeader)
	}
	if err != nil {
		return err
	}
	_, err = io.Copy(part, reader)
	return err
}

func canvasTaskImageType(data []byte) (string, string) {
	switch http.DetectContentType(data) {
	case "image/jpeg":
		return "image/jpeg", ".jpg"
	case "image/png":
		return "image/png", ".png"
	case "image/webp":
		return "image/webp", ".webp"
	default:
		return "", ""
	}
}

func readAIModelFromBody(body []byte, contentType string) string {
	if strings.HasPrefix(contentType, "multipart/form-data") {
		return readMultipartModel(body, contentType)
	}
	var payload struct {
		Model string `json:"model"`
	}
	_ = json.Unmarshal(body, &payload)
	return strings.TrimSpace(payload.Model)
}

func readWrappedTaskError(payload []byte) string {
	return service.MediaReadWrappedTaskError(payload)
}

func imageBytesFromAIResponse(payload []byte) ([]byte, string, error) {
	candidates, err := imageCandidatesFromAIResponse(payload, "", false)
	if err != nil {
		return nil, "", err
	}
	for _, candidate := range candidates {
		data, mimeType, err := imageCandidateBytes(candidate)
		if err == nil && len(data) > 0 {
			return data, mimeType, nil
		}
	}
	return nil, "", errors.New("图片接口没有返回图片")
}

func imageURLsFromAIResponse(payload []byte, contentType string, collectAll bool, includeChatImages bool) ([]string, string, int64, error) {
	return service.MediaImageURLsFromAIResponse(payload, contentType, collectAll, includeChatImages)
}

func imageCandidatesFromAIResponse(payload []byte, contentType string, includeChatImages bool) ([]string, error) {
	return service.MediaImageCandidatesFromAIResponse(payload, contentType, includeChatImages)
}

func imageCandidateBytes(value string) ([]byte, string, error) {
	return service.MediaImageCandidateBytes(value)
}

func persistCanvasImageResults(user model.AuthUser, candidates []string) ([]string, string, string, int64, int, int, error) {
	ctx := service.WithUser(context.Background(), user)
	urls := make([]string, 0, len(candidates))
	storageKey, mimeType := "", ""
	var size int64
	width, height := 0, 0
	for _, candidate := range candidates {
		data, detectedMimeType, err := imageCandidateBytes(candidate)
		if err != nil {
			return nil, "", "", 0, 0, 0, err
		}
		imageWidth, imageHeight := imageSize(data)
		if imageWidth <= 0 || imageHeight <= 0 {
			return nil, "", "", 0, 0, 0, errors.New("上游没有返回可识别的图片文件")
		}
		uploaded, err := service.UploadStorageObject(ctx, "canvas-image", detectedMimeType, data)
		if err != nil {
			return nil, "", "", 0, 0, 0, err
		}
		urls = append(urls, uploaded.URL)
		if len(urls) == 1 {
			storageKey, mimeType, size = uploaded.StorageKey, uploaded.MimeType, uploaded.Bytes
			width, height = imageWidth, imageHeight
		}
	}
	if len(urls) == 0 {
		return nil, "", "", 0, 0, 0, errors.New("图片接口没有返回图片")
	}
	return urls, storageKey, mimeType, size, width, height, nil
}

func imageSize(data []byte) (int, int) {
	return service.MediaImageSize(data)
}

func taskTime() string {
	return time.Now().UTC().Format(time.RFC3339Nano)
}

func readCanvasTaskSources(r *http.Request) []string {
	values := r.URL.Query()["source"]
	result := make([]string, 0, len(values))
	for _, value := range values {
		for _, item := range strings.Split(value, ",") {
			if strings.TrimSpace(item) != "" {
				result = append(result, strings.TrimSpace(item))
			}
		}
	}
	return result
}
