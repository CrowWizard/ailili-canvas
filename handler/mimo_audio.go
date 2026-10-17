package handler

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/CrowWizard/canvas/service"
)

func normalizeMiMoTTSBody(body []byte, contentType string, modelName string) ([]byte, string, error) {
	return service.MediaNormalizeMiMoTTSBody(body, contentType, modelName)
}

func copyMiMoTTSResponse(w http.ResponseWriter, response *http.Response, logContext aiLogContext, onFailure func()) bool {
	if logContext.Endpoint != "/audio/speech" || !service.IsMiMoTTSModelName(logContext.Model) {
		return false
	}
	payload, err := io.ReadAll(io.LimitReader(response.Body, (80<<20)+1))
	if err != nil || len(payload) > 80<<20 {
		failAIProxyBilling(logContext, "音频响应读取未完成", false)
		setAIProxyBillingHeaders(w, logContext)
		if onFailure != nil {
			onFailure()
		}
		saveAIProxyLog(logContext, response.StatusCode, "", "MiMo TTS 响应读取未完成")
		Fail(w, "MiMo TTS 响应读取失败")
		return true
	}
	var root struct {
		Choices []struct {
			Message struct {
				Audio *struct {
					Data string `json:"data"`
				} `json:"audio"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(payload, &root); err != nil || len(root.Choices) == 0 || root.Choices[0].Message.Audio == nil || strings.TrimSpace(root.Choices[0].Message.Audio.Data) == "" {
		failAIProxyBilling(logContext, "音频接口没有返回可核实的音频", aiResponseDeclaredFailure(payload))
		setAIProxyBillingHeaders(w, logContext)
		if onFailure != nil {
			onFailure()
		}
		saveAIProxyLog(logContext, response.StatusCode, string(payload), "MiMo TTS 未返回音频数据")
		Fail(w, "MiMo TTS 未返回音频数据")
		return true
	}
	audioBytes, err := base64.StdEncoding.DecodeString(root.Choices[0].Message.Audio.Data)
	if err != nil {
		failAIProxyBilling(logContext, "音频响应编码无效，需人工核对", false)
		setAIProxyBillingHeaders(w, logContext)
		if onFailure != nil {
			onFailure()
		}
		saveAIProxyLog(logContext, response.StatusCode, "[invalid base64 audio]", err.Error())
		Fail(w, "MiMo TTS 音频解码失败")
		return true
	}
	billingErr := settleAIProxyBilling(logContext, payload, "application/json")
	setAIProxyBillingHeaders(w, logContext)
	mimeType := http.DetectContentType(audioBytes)
	if mimeType == "audio/wave" {
		mimeType = "audio/wav"
	}
	w.Header().Set("Content-Type", mimeType)
	w.Header().Del("Content-Length")
	w.WriteHeader(response.StatusCode)
	_, _ = w.Write(audioBytes)
	saveAIProxyLog(logContext, response.StatusCode, "[binary audio]", billingErrorText(billingErr))
	return true
}
