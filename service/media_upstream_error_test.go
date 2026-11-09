package service

import (
	"testing"
)

func TestMediaReadUpstreamAIErrorMessageMapsVolcengineAudioErrors(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		status  int
		message string
	}{
		{name: "reference size", body: `{"code":45001001,"message":"audio reference size %!f(int=00)MB exceeds maximum of 17.97MB%!(EXTRA float64=10"}`, status: 400, message: "参考音频或图片大小超出限制，请缩小文件后重试"},
		{name: "missing speaker", body: `{"code":45001115,"message":"speaker not found"}`, status: 400, message: "参考音色不存在，请检查所选音色后重试"},
		{name: "text length", body: `{"code":45001116,"message":"text_prompt length 3961 exceeds maximum of 3000"}`, status: 400, message: "提示词长度超出限制，请缩短文本后重试"},
		{name: "reference duration", body: `{"code":45001117,"message":"audio reference duration 99.68s exceeds maximum of 30.00s"}`, status: 400, message: "参考音频时长超出限制，请缩短音频后重试"},
		{name: "input text audit", body: `{"code":45001125,"message":"demo text audit failed"}`, status: 400, message: "输入文本未通过内容安全审核，请调整文本后重试"},
		{name: "voiceprint audit", body: `{"code":45001104,"message":"sensitive voiceprint detected"}`, status: 400, message: "参考音频未通过声纹安全检查，请更换音频或使用授权音色"},
		{name: "input audio audit", body: `{"code":45001127,"message":"code:1127, message:audio risk audit rejected"}`, status: 400, message: "参考音频未通过内容安全审核，请更换音频后重试"},
		{name: "input image audit", body: `{"code":45001130,"message":"prompt image audit reject"}`, status: 400, message: "参考图片未通过内容安全审核，请更换图片后重试"},
		{name: "audio download", body: `{"code":45001131,"message":"download audio error from private-host"}`, status: 400, message: "供应商读取参考音频失败，请检查音频地址后重试"},
		{name: "image download", body: `{"code":45001132,"message":"download image error from private-host"}`, status: 400, message: "供应商读取参考图片失败，请检查图片地址后重试"},
		{name: "duration out of range", body: `{"code":40000020,"message":"InvalidPayload:DurationOutOfRange"}`, status: 400, message: "预测合成音频时长超出限制，请缩短文本或调整参数后重试"},
		{name: "text safety filter", body: `{"code":40000020,"message":"InvalidPayload:TextAgent:LLMSafetyFilterTriggered"}`, status: 400, message: "输入文本未通过内容安全审核，请调整文本后重试"},
		{name: "image size", body: `{"code":40000020,"message":"InvalidPayload:ImageSizeOutOfRange"}`, status: 400, message: "参考图片大小超出限制，请调整图片后重试"},
		{name: "readable text ratio", body: `{"code":40402002,"message":"TTSInvalidText:ReadableTextRatioTooLow"}`, status: 400, message: "文本中可合成内容比例不足，请检查并调整文本后重试"},
		{name: "internal failure", body: `{"code":55001309,"message":"audio generate internal error"}`, status: 500, message: "音频生成服务暂时失败，请稍后重试"},
		{name: "output audio audit", body: `{"code":55001310,"message":"audio risk audit rejected"}`, status: 500, message: "生成的音频未通过内容安全审核，请修改输入后重试"},
		{name: "output voiceprint audit", body: `{"code":55001311,"message":"sensitive voiceprint detected"}`, status: 500, message: "生成的音频未通过声纹安全检查，请修改输入后重试"},
		{name: "unknown volcengine code", body: `{"code":45009999,"message":"internal detail"}`, status: 400, message: "上游语音服务返回未识别错误，请稍后重试"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := mediaReadUpstreamAIErrorMessage([]byte(test.body), test.status, true); got != test.message {
				t.Fatalf("message = %q, want %q", got, test.message)
			}
		})
	}
}

func TestMediaReadUpstreamAIErrorMessageDoesNotMapOtherProviders(t *testing.T) {
	const body = `{"code":45001127,"message":"provider-specific failure"}`
	if got := MediaReadUpstreamAIErrorMessage([]byte(body), 400); got != "provider-specific failure" {
		t.Fatalf("message = %q, want original provider message", got)
	}
}

func TestMediaReadUpstreamAIErrorMessagePreservesOtherProviders(t *testing.T) {
	const body = `{"error":{"message":"provider-specific failure"}}`
	if got := MediaReadUpstreamAIErrorMessage([]byte(body), 400); got != "provider-specific failure" {
		t.Fatalf("message = %q, want original provider message", got)
	}
}
