package handler

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/CrowWizard/ailili-canvas/model"
	"github.com/CrowWizard/ailili-canvas/service"
)

func normalizeAPIMartImageBody(body []byte, contentType string, modelName string, channel model.ModelChannel) ([]byte, string, error) {
	return service.MediaNormalizeAPIMartImageBody(body, contentType, modelName, channel)
}

func copyAPIMartImageResponse(w http.ResponseWriter, response *http.Response, request *http.Request, channel model.ModelChannel, logContext aiLogContext, onFailure func()) bool {
	if !strings.Contains(request.URL.Path, "/images/generations") && !strings.Contains(request.URL.Path, "/images/edits") {
		return false
	}

	payload, _ := io.ReadAll(response.Body)
	if imageURLs, ok := readAPIMartDirectImageURLs(payload); ok {
		writeAPIMartImagesResponse(w, response.StatusCode, imageURLs, logContext)
		return true
	}

	taskID, _, ok := readAPIMartCreateTask(payload)
	if !ok {
		w.WriteHeader(response.StatusCode)
		_, _ = w.Write(payload)
		saveAIProxyLog(logContext, response.StatusCode, string(payload), "")
		return true
	}

	imageURLs, errorMessage := pollAPIMartImageTask(request, channel, taskID)
	if errorMessage != "" {
		if onFailure != nil {
			onFailure()
		}
		writeAPIMartImageError(w, response.StatusCode, errorMessage, logContext)
		return true
	}
	writeAPIMartImagesResponse(w, response.StatusCode, imageURLs, logContext)
	return true
}

func pollAPIMartImageTask(request *http.Request, channel model.ModelChannel, taskID string) ([]string, string) {
	pollURL := buildAPIMartTaskURL(channel, taskID)
	for attempt := 0; attempt < 300; attempt++ {
		if attempt > 0 {
			select {
			case <-request.Context().Done():
				return nil, request.Context().Err().Error()
			case <-time.After(2 * time.Second):
			}
		}

		pollRequest, err := http.NewRequestWithContext(request.Context(), http.MethodGet, pollURL, nil)
		if err != nil {
			return nil, err.Error()
		}
		pollRequest.Header.Set("Authorization", "Bearer "+channel.APIKey)
		response, err := service.HTTPClientForChannel(channel).Do(pollRequest)
		if err != nil {
			return nil, err.Error()
		}
		body, _ := io.ReadAll(io.LimitReader(response.Body, 512*1024))
		_ = response.Body.Close()
		if response.StatusCode >= http.StatusBadRequest {
			return nil, readUpstreamAIErrorMessage(body, response.StatusCode)
		}
		imageURLs, done, errorMessage := readAPIMartImageTaskResult(body)
		if errorMessage != "" {
			return nil, errorMessage
		}
		if done {
			if len(imageURLs) == 0 {
				return nil, "APIMart image task completed but returned no image URL"
			}
			return imageURLs, ""
		}
	}
	return nil, "APIMart image task timed out"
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
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	_, _ = w.Write(encoded)
	saveAIProxyLog(logContext, statusCode, string(encoded), "")
}

func writeAPIMartImageError(w http.ResponseWriter, statusCode int, message string, logContext aiLogContext) {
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
