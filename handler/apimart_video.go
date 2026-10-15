package handler

import (
	"io"
	"net/http"
	"strings"

	"github.com/CrowWizard/ailili-canvas/model"
	"github.com/CrowWizard/ailili-canvas/service"
)

func isAPIMartChannel(channel model.ModelChannel, unused1 string) bool {
	return service.MediaIsAPIMartChannel(channel, unused1)
}

func normalizeAPIMartVideoBody(body []byte, contentType string, modelName string, channel model.ModelChannel) ([]byte, string, error) {
	return service.MediaNormalizeAPIMartVideoBody(body, contentType, modelName, channel)
}

func copyAPIMartVideoResponse(w http.ResponseWriter, response *http.Response, request *http.Request, channel model.ModelChannel, logContext aiLogContext) bool {
	if strings.Contains(request.URL.Path, "/videos/generations") {
		payload, _ := io.ReadAll(response.Body)
		responseBody := string(payload)
		if transformed, ok := transformAPIMartCreateVideoResponse(payload, logContext.Model); ok {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(response.StatusCode)
			_, _ = w.Write(transformed)
			saveAIProxyLog(logContext, response.StatusCode, string(transformed), "")
			return true
		}
		w.WriteHeader(response.StatusCode)
		_, _ = w.Write(payload)
		saveAIProxyLog(logContext, response.StatusCode, responseBody, "")
		return true
	}

	if strings.Contains(request.URL.Path, "/tasks/") {
		payload, _ := io.ReadAll(response.Body)
		responseBody := string(payload)
		if transformed, ok := transformAPIMartTaskResponse(payload, logContext.Model); ok {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(response.StatusCode)
			_, _ = w.Write(transformed)
			saveAIProxyLog(logContext, response.StatusCode, string(transformed), "")
			return true
		}
		w.WriteHeader(response.StatusCode)
		_, _ = w.Write(payload)
		saveAIProxyLog(logContext, response.StatusCode, responseBody, "")
		return true
	}
	return false
}

func transformAPIMartCreateVideoResponse(payload []byte, modelName string) ([]byte, bool) {
	return service.MediaTransformAPIMartCreateVideoResponse(payload, modelName)
}

func transformAPIMartTaskResponse(payload []byte, modelName string) ([]byte, bool) {
	return service.MediaTransformAPIMartTaskResponse(payload, modelName)
}

func readAPIMartCreateTask(payload []byte) (string, string, bool) {
	return service.MediaReadAPIMartCreateTask(payload)
}

func buildAPIMartTaskURL(channel model.ModelChannel, taskID string) string {
	return service.MediaBuildAPIMartTaskURL(channel, taskID)
}
