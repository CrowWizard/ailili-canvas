package service

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"

	"github.com/CrowWizard/canvas/model"
)

func billingUsesRequest(charge model.BillingCharge) bool {
	var price model.ModelCost
	return json.Unmarshal([]byte(charge.PricingJSON), &price) == nil && price.UsageSource == "request"
}

// 只能由已确认生成成功的内部入口调用，不能以 HTTP 受理或客户端声明替代成功事实。
func (billing *ModelBilling) settleConfirmed(usage model.BillingUsage) error {
	if billing == nil {
		return nil
	}
	billing.mu.Lock()
	charge := billing.Charge
	billing.mu.Unlock()
	usage, err := billingConfirmedUsage(charge, usage)
	return billing.settleResponseUsage(usage, err)
}

func billingConfirmedUsage(charge model.BillingCharge, usage model.BillingUsage) (model.BillingUsage, error) {
	if !billingUsesRequest(charge) {
		return usage, nil
	}
	var price model.ModelCost
	var request model.BillingRequest
	if json.Unmarshal([]byte(charge.PricingJSON), &price) != nil ||
		json.Unmarshal([]byte(charge.RequestJSON), &request) != nil {
		return model.BillingUsage{}, errors.New("账单计价快照异常")
	}
	if err := ValidateModelCost(price); err != nil {
		return model.BillingUsage{}, err
	}
	return billingRequestedUsage(price, request)
}

func billingRequestedUsage(price model.ModelCost, request model.BillingRequest) (model.BillingUsage, error) {
	usage := model.BillingUsage{Requested: true, Size: request.Size, Quality: request.Quality, Audio: request.Audio}
	switch price.Type {
	case model.AIModelTypeImage:
		if request.Count <= 0 {
			return usage, errors.New("账单缺少请求图片数量")
		}
		usage.Images = request.Count
	case model.AIModelTypeVideo:
		if price.Video.Unit == "second" && request.DurationMillis <= 0 {
			return usage, errors.New("账单缺少请求视频时长")
		}
		usage.DurationMillis = request.DurationMillis
	case model.AIModelTypeAudio:
	default:
		return usage, errors.New("该计费单位不支持请求参数计量")
	}
	return usage, nil
}

func billingResponseCompleted(kind model.AIModelType, payload []byte, contentType string) bool {
	if kind == model.AIModelTypeAudio && strings.HasPrefix(strings.ToLower(contentType), "audio/") {
		return len(payload) > 0
	}
	root, err := billingJSONObject(payload)
	if err != nil {
		return false
	}
	result := billingVideoObject(root)
	if generation, ok := root["generation"].(map[string]any); ok {
		for key, value := range generation {
			result[key] = value
		}
	}
	for _, envelope := range []map[string]any{root, result} {
		eventType := billingString(envelope["type"])
		if eventType == "error" || eventType == "response.failed" || eventType == "response.incomplete" {
			return false
		}
		for _, key := range []string{"error", "errorMessage"} {
			value := envelope[key]
			if value == nil || value == "" {
				continue
			}
			object, ok := value.(map[string]any)
			if !ok || len(object) != 0 {
				return false
			}
		}
		status := billingString(billingFirst(envelope, "status", "state", "task_status"))
		if status != "" && !IsCompletedVideoTaskStatus(status) {
			return false
		}
	}
	status := billingString(billingFirst(result, "status", "state", "task_status"))
	if done, ok := root["done"].(bool); ok && !done {
		return false
	}
	switch kind {
	case model.AIModelTypeImage:
		if candidates, ok := root["candidates"].([]any); ok {
			for _, candidate := range candidates {
				if item, ok := candidate.(map[string]any); ok {
					reason := billingString(item["finishReason"])
					if reason != "" && reason != "STOP" {
						return false
					}
				}
			}
		}
		return billingOutputImageCount(root, 0) > 0
	case model.AIModelTypeAudio:
		return billingHasAudio(root, 0)
	case model.AIModelTypeVideo:
		if status != "" {
			return true
		}
	default:
		return false
	}
	return billingHasFinalVideoOutput(root, 0)
}

// 请求计量只复用流中的成功事实，不依赖供应商计数；不完整帧和失败记录不能被后续记录覆盖。
func (c *BillingUsageCapture) captureCompletion(event []byte, root map[string]any) {
	if bytes.Equal(event, []byte("[DONE]")) {
		c.sourceDone = true
		return
	}
	if root == nil {
		c.sourceInvalid = true
		return
	}
	kind := billingString(root["type"])
	if root["error"] != nil || kind == "error" || kind == "response.failed" || kind == "response.incomplete" {
		c.sourceInvalid = true
		return
	}
	status := billingString(billingFirst(root, "status", "state", "task_status"))
	if status != "" && !IsCompletedVideoTaskStatus(status) {
		c.sourceOutput = false
		if IsFailedVideoTaskStatus(status) {
			c.sourceInvalid = true
		}
		return
	}
	c.sourceOutput = c.sourceOutput || billingResponseCompleted(c.kind, event, "application/json")
	if kind == "response.completed" || kind == "image_generation.completed" || IsCompletedVideoTaskStatus(status) {
		c.sourceDone = true
	}
	if candidates, ok := root["candidates"].([]any); ok {
		for _, candidate := range candidates {
			if item, ok := candidate.(map[string]any); ok {
				reason := billingString(item["finishReason"])
				if reason == "STOP" {
					c.sourceDone = true
				}
				if reason != "" && reason != "STOP" {
					c.sourceInvalid = true
				}
			}
		}
	}
}

func billingRequestedCaptureUsage(charge model.BillingCharge, c *BillingUsageCapture) (model.BillingUsage, error) {
	if c.mode == 'j' && !c.nativeOverflow {
		return billingResponseUsage(charge, c.native, "application/json")
	}
	if c.mode != 's' || c.sourceInvalid || !c.sourceDone || !c.sourceOutput ||
		len(c.line) > 0 || len(c.event) > 0 || c.droppingLine || c.droppingEvent {
		return model.BillingUsage{}, errBillingUsageMissing
	}
	return billingConfirmedUsage(charge, model.BillingUsage{})
}
