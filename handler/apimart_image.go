package handler

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/service"
)

func normalizeAPIMartImageBody(body []byte, contentType string, modelName string, channel model.ModelChannel) ([]byte, string, error) {
	return service.MediaNormalizeAPIMartImageBody(body, contentType, modelName, channel)
}

func copyAPIMartImageResponse(w http.ResponseWriter, response *http.Response, request *http.Request, channel model.ModelChannel, logContext aiLogContext, onFailure func()) bool {
	if !strings.Contains(request.URL.Path, "/images/generations") && !strings.Contains(request.URL.Path, "/images/edits") {
		return false
	}

	payload, readErr := io.ReadAll(io.LimitReader(response.Body, (80<<20)+1))
	if readErr != nil || len(payload) > 80<<20 {
		failAIProxyBilling(logContext, "图片提交响应不完整，需核对费用", false)
		if onFailure != nil {
			onFailure()
		}
		writeAPIMartImageError(w, http.StatusBadGateway, "图片提交结果未知，预冻结算力点已保留", logContext)
		return true
	}
	if imageURLs, ok := readAPIMartDirectImageURLs(payload); ok {
		writeAPIMartImagesResponse(w, response.StatusCode, imageURLs, logContext)
		return true
	}

	taskID, _, ok := readAPIMartCreateTask(payload)
	if !ok {
		failAIProxyBilling(logContext, "图片接口没有返回可核实结果", aiResponseDeclaredFailure(payload))
		setAIProxyBillingHeaders(w, logContext)
		w.WriteHeader(response.StatusCode)
		_, _ = w.Write(payload)
		saveAIProxyLog(logContext, response.StatusCode, string(payload), "")
		return true
	}

	imageURLs, errorMessage, definite := pollAPIMartImageTask(request, channel, taskID)
	if errorMessage != "" {
		failAIProxyBilling(logContext, "图片任务未成功完成", definite)
		if onFailure != nil {
			onFailure()
		}
		writeAPIMartImageError(w, response.StatusCode, errorMessage, logContext)
		return true
	}
	writeAPIMartImagesResponse(w, response.StatusCode, imageURLs, logContext)
	return true
}

func pollAPIMartImageTask(request *http.Request, channel model.ModelChannel, taskID string) ([]string, string, bool) {
	pollURL := buildAPIMartTaskURL(channel, taskID)
	for attempt := 0; attempt < 300; attempt++ {
		if attempt > 0 {
			select {
			case <-request.Context().Done():
				return nil, request.Context().Err().Error(), false
			case <-time.After(2 * time.Second):
			}
		}

		pollRequest, err := http.NewRequestWithContext(request.Context(), http.MethodGet, pollURL, nil)
		if err != nil {
			return nil, err.Error(), false
		}
		pollRequest.Header.Set("Authorization", "Bearer "+channel.APIKey)
		response, err := service.HTTPClientForChannel(channel).Do(pollRequest)
		if err != nil {
			return nil, err.Error(), false
		}
		body, _ := io.ReadAll(io.LimitReader(response.Body, 512*1024))
		_ = response.Body.Close()
		if response.StatusCode >= http.StatusBadRequest {
			return nil, readUpstreamAIErrorMessage(body, response.StatusCode), false
		}
		imageURLs, done, errorMessage := readAPIMartImageTaskResult(body)
		if errorMessage != "" {
			return nil, errorMessage, true
		}
		if done {
			if len(imageURLs) == 0 {
				return nil, "APIMart image task completed but returned no image URL", true
			}
			return imageURLs, "", false
		}
	}
	return nil, "APIMart image task timed out", false
}

func readAPIMartImageTaskResult(payload []byte) ([]string, bool, string) {
	return service.MediaReadAPIMartImageTaskResult(payload)
}

func readAPIMartDirectImageURLs(payload []byte) ([]string, bool) {
	return service.MediaReadAPIMartDirectImageURLs(payload)
}

func writeAPIMartImagesResponse(w http.ResponseWriter, statusCode int, imageURLs []string, logContext aiLogContext) {
	items := make([]map[string]any, 0, len(imageURLs))
	for _, imageURL := range imageURLs {
		items = append(items, map[string]any{"url": imageURL})
	}
	converted := map[string]any{
		"created": time.Now().Unix(),
		"data":    items,
	}
	encoded, err := json.Marshal(converted)
	if err != nil {
		writeAPIMartImageError(w, statusCode, err.Error(), logContext)
		return
	}
	billingErr := settleAIProxyBilling(logContext, encoded, "application/json")
	setAIProxyBillingHeaders(w, logContext)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	_, _ = w.Write(encoded)
	saveAIProxyLog(logContext, statusCode, string(encoded), billingErrorText(billingErr))
}

func writeAPIMartImageError(w http.ResponseWriter, statusCode int, message string, logContext aiLogContext) {
	setAIProxyBillingHeaders(w, logContext)
	if statusCode < http.StatusBadRequest {
		statusCode = http.StatusBadGateway
	}
	body, _ := json.Marshal(map[string]any{
		"error": map[string]any{
			"message": message,
		},
	})
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	_, _ = w.Write(body)
	saveAIProxyLog(logContext, statusCode, string(body), message)
}
