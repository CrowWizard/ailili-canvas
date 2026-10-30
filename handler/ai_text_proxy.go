package handler

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/service"
)

func isStreamingTextAIRequest(modelType model.AIModelType, endpoint string, body []byte, contentType string) bool {
	if modelType != model.AIModelTypeText || endpoint != "/chat/completions" && endpoint != "/responses" || strings.HasPrefix(strings.ToLower(contentType), "multipart/") {
		return false
	}
	var payload struct {
		Tools []struct {
			Type string `json:"type"`
		} `json:"tools"`
		ToolChoice       json.RawMessage `json:"tool_choice"`
		Modalities       []string        `json:"modalities"`
		Audio            json.RawMessage `json:"audio"`
		GenerationConfig struct {
			ResponseModalities []string        `json:"responseModalities"`
			SpeechConfig       json.RawMessage `json:"speechConfig"`
		} `json:"generationConfig"`
	}
	if json.Unmarshal(body, &payload) != nil {
		return false
	}
	for _, tool := range payload.Tools {
		if isAIMediaGenerationTool(tool.Type) {
			return false
		}
	}
	var toolChoice struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(payload.ToolChoice, &toolChoice) == nil && isAIMediaGenerationTool(toolChoice.Type) {
		return false
	}
	for _, modalities := range [][]string{payload.Modalities, payload.GenerationConfig.ResponseModalities} {
		for _, modality := range modalities {
			if !strings.EqualFold(strings.TrimSpace(modality), "text") {
				return false
			}
		}
	}
	return !hasAIJSONValue(payload.Audio) && !hasAIJSONValue(payload.GenerationConfig.SpeechConfig)
}

func isAIMediaGenerationTool(toolType string) bool {
	switch strings.ToLower(strings.TrimSpace(toolType)) {
	case "image_generation", "video_generation", "audio_generation":
		return true
	default:
		return false
	}
}

func hasAIJSONValue(value json.RawMessage) bool {
	return len(value) > 0 && !bytes.Equal(bytes.TrimSpace(value), []byte("null"))
}

func doTextProviderRequest(client *http.Client, request *http.Request) (*http.Response, error) {
	const maxAttempts = 3
	for attempt := range maxAttempts {
		if attempt > 0 {
			body, err := request.GetBody()
			if err != nil {
				return nil, err
			}
			request.Body = body
			timer := time.NewTimer(time.Duration(attempt) * 500 * time.Millisecond)
			select {
			case <-request.Context().Done():
				timer.Stop()
				return nil, request.Context().Err()
			case <-timer.C:
			}
		}
		response, err := client.Do(request)
		if err != nil || !isRetryableTextStatus(response.StatusCode) || attempt == maxAttempts-1 || request.GetBody == nil {
			return response, err
		}
		response.Body.Close()
	}
	return nil, request.Context().Err()
}

func isRetryableTextStatus(status int) bool {
	return status == http.StatusBadGateway || status == http.StatusServiceUnavailable || status == http.StatusGatewayTimeout
}
func copyAITextResponse(w http.ResponseWriter, response *http.Response, channel model.ModelChannel, logContext aiLogContext, onFailure func()) {
	capture := &aiTextStreamCapture{}
	var completion *service.BillingStreamGate
	setAIProxyBillingHeaders(w, logContext)
	if logContext.ClientStream {
		copyAITextResponseHeaders(w, response, true)
		w.WriteHeader(response.StatusCode)
		capture.writer = w
		if logContext.Billing != nil {
			completion = service.NewBillingStreamGate(w)
			capture.writer = completion
		}
	}
	response.Body = struct {
		io.Reader
		io.Closer
	}{Reader: io.TeeReader(response.Body, capture), Closer: response.Body}
	payload, err := service.ReadStreamingTextResponse(response, channel, logContext.Endpoint)
	if err != nil {
		if completion != nil {
			completion.Discard()
		}
		log.Printf("AI proxy text stream failed: endpoint=%s model=%s err=%v", logContext.Endpoint, logContext.Model, err)
		failAIProxyBilling(logContext, "文本推理未完整完成", service.IsDefiniteTextFailure(err))
		if onFailure != nil {
			onFailure()
		}
		saveAIProxyLog(logContext, response.StatusCode, capture.log.String(), err.Error())
		if logContext.ClientStream {
			_, _ = io.WriteString(w, "\n\ndata: {\"error\":{\"message\":\"AI 接口响应失败\"}}\n\n")
			if flusher, ok := w.(http.Flusher); ok {
				flusher.Flush()
			}
		} else {
			Fail(w, "AI 接口请求失败")
		}
		return
	}
	if billingErr := settleAIProxyBilling(logContext, payload, "application/json"); billingErr != nil {
		if completion != nil {
			completion.Discard()
		}
		saveAIProxyLog(logContext, response.StatusCode, string(payload), billingErr.Error())
		if logContext.ClientStream {
			noteAIProxyStreamBillingFailure(w)
		} else {
			FailError(w, billingErr)
		}
		return
	}
	if completion != nil {
		if err := completion.Commit(); err != nil {
			saveAIProxyLog(logContext, response.StatusCode, string(payload), err.Error())
			return
		}
	}
	if !logContext.ClientStream {
		setAIProxyBillingHeaders(w, logContext)
	}
	if !logContext.ClientStream {
		copyAITextResponseHeaders(w, response, false)
		w.WriteHeader(response.StatusCode)
		if _, err := w.Write(payload); err != nil {
			if onFailure != nil {
				onFailure()
			}
			saveAIProxyLog(logContext, response.StatusCode, string(payload), err.Error())
			return
		}
	}
	saveAIProxyLog(logContext, response.StatusCode, string(payload), "")
}

func copyAITextResponseHeaders(w http.ResponseWriter, response *http.Response, streaming bool) {
	for key, values := range response.Header {
		if strings.EqualFold(key, "Content-Length") || !streaming && (strings.EqualFold(key, "Content-Type") || strings.EqualFold(key, "Transfer-Encoding")) {
			continue
		}
		for _, value := range values {
			w.Header().Add(key, value)
		}
	}
	if !streaming {
		w.Header().Set("Content-Type", "application/json")
	}
}

type aiTextStreamCapture struct {
	writer http.ResponseWriter
	log    strings.Builder
}

func (capture *aiTextStreamCapture) Write(payload []byte) (int, error) {
	n := len(payload)
	var err error
	if capture.writer != nil {
		n, err = capture.writer.Write(payload)
		if n > 0 {
			if flusher, ok := capture.writer.(http.Flusher); ok {
				flusher.Flush()
			}
		}
	}
	if capture.log.Len() < 64*1024 {
		_, _ = capture.log.Write(payload[:min(n, 64*1024-capture.log.Len())])
	}
	return n, err
}
