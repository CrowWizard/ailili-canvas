package service

import (
	"bytes"
	"fmt"
	"math"
	"mime/multipart"
	"strings"
	"testing"

	"github.com/CrowWizard/canvas/model"
)

func billingTestTextPrice() model.ModelCost {
	return model.ModelCost{Model: "typed-model", Type: model.AIModelTypeText, ReserveCredits: 10, Text: &model.TextModelPrice{InputCredits: 1000000, OutputCredits: 2000000, CachedInputCredits: 100000}}
}
func TestBillingTextCacheAndOnceRounding(t *testing.T) {
	p := billingTestTextPrice()
	u, err := ParseBillingUsage(p.Type, []byte(`{"usage":{"prompt_tokens":10,"completion_tokens":3,"total_tokens":13,"prompt_tokens_details":{"cached_tokens":4},"completion_tokens_details":{"reasoning_tokens":2}}}`), "application/json")
	if err != nil {
		t.Fatal(err)
	}
	got, err := CalculateModelBilling(p, model.BillingRequest{}, u)
	if err != nil || got != 13 {
		t.Fatalf("cache subtraction/reasoning charged incorrectly: %d %v", got, err)
	}
	p.Text = &model.TextModelPrice{InputCredits: 1, OutputCredits: 1, CachedInputCredits: 1}
	for _, tc := range []struct {
		input, output int64
		want          int
	}{{1, 1, 1}, {500000, 500000, 1}, {500000, 500001, 2}, {0, 0, 0}} {
		got, err = CalculateModelBilling(p, model.BillingRequest{}, model.BillingUsage{Reported: true, InputTokens: tc.input, OutputTokens: tc.output})
		if err != nil || got != tc.want {
			t.Fatalf("once-rounding %+v: %d %v", tc, got, err)
		}
	}
	p.Text.InputCredits = math.MaxInt64
	if _, err = CalculateModelBilling(p, model.BillingRequest{}, model.BillingUsage{Reported: true, InputTokens: math.MaxInt64}); err == nil {
		t.Fatal("overflow charge accepted")
	}
}
func TestBillingUsageProtocolsAndInvalidCounters(t *testing.T) {
	for _, raw := range []string{
		`{"usage":{"prompt_tokens":10,"completion_tokens":4,"prompt_tokens_details":{"cached_tokens":6}}}`,
		`{"response":{"usage":{"input_tokens":10,"output_tokens":4,"input_tokens_details":{"cached_tokens":6}}}}`,
		`{"usageMetadata":{"promptTokenCount":10,"candidatesTokenCount":3,"thoughtsTokenCount":1,"cachedContentTokenCount":6,"totalTokenCount":14}}`,
	} {
		u, err := ParseBillingUsage(model.AIModelTypeText, []byte(raw), "application/json")
		if err != nil || u.InputTokens != 10 || u.OutputTokens != 4 || u.CachedInputTokens != 6 {
			t.Fatalf("normalization: %+v %v", u, err)
		}
	}
	for _, raw := range []string{
		`{}`, `{"usage":{}}`, `{"usage":{"prompt_tokens":1}}`, `{"usage":{"prompt_tokens":-1,"completion_tokens":0}}`,
		`{"usage":{"prompt_tokens":1.5,"completion_tokens":0}}`, `{"usage":{"prompt_tokens":9223372036854775808,"completion_tokens":0}}`,
		`{"usage":{"prompt_tokens":1,"completion_tokens":0,"prompt_tokens_details":{"cached_tokens":2}}}`,
		`{"usage":{"prompt_tokens":2,"completion_tokens":3,"total_tokens":4}}`,
		`{"usageMetadata":{"promptTokenCount":1,"candidatesTokenCount":9223372036854775807,"thoughtsTokenCount":1}}`,
	} {
		if _, err := ParseBillingUsage(model.AIModelTypeText, []byte(raw), "application/json"); err == nil {
			t.Fatalf("invalid/partial usage accepted: %s", raw)
		}
	}
}
func TestBillingImageQuoteMultipartAndPartialOutputs(t *testing.T) {
	p := model.ModelCost{Model: "image", Type: model.AIModelTypeImage, Image: &model.ImageModelPrice{Rules: []model.ImagePriceRule{{Size: "1024x1024", Quality: "high", Credits: 7}, {Size: "auto", Quality: "auto", Credits: 2}}}}
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	for k, v := range map[string]string{"size": " 1024X1024 ", "quality": "HIGH", "n": "3"} {
		if err := w.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	part, err := w.CreateFormFile("image", "reference.png")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write([]byte("input image not a billable output"))
	_ = w.Close()
	q, reserve, err := QuoteModelBilling(p, body.Bytes(), w.FormDataContentType())
	if err != nil || reserve != 21 {
		t.Fatalf("quote: %+v %d %v", q, reserve, err)
	}
	u, err := ParseBillingUsage(p.Type, []byte(`{"data":[{"url":"https://output/one"},{"b64_json":"aGVsbG8="},{"error":{"message":"failed"}}],"reference_images":[{"url":"https://input"}],"n":3}`), "application/json")
	if err != nil || u.Images != 2 {
		t.Fatalf("partial count: %+v %v", u, err)
	}
	actual, err := CalculateModelBilling(p, q, u)
	if err != nil || actual != 14 {
		t.Fatalf("partial settlement: %d %v", actual, err)
	}
	if _, _, err = QuoteModelBilling(p, []byte(`{"size":"unknown","quality":"high"}`), "application/json"); err == nil {
		t.Fatal("missing image tier accepted")
	}
	for _, raw := range []string{`{"candidates":[{"content":{"parts":[{"inlineData":{"mimeType":"image/png","data":"AA=="}},{"text":"not another image"}]}}]}`, `{"predictions":[{"bytesBase64Encoded":"AA=="}]}`} {
		u, err = ParseBillingUsage(p.Type, []byte(raw), "application/json")
		if err != nil || u.Images != 1 {
			t.Fatalf("native image: %+v %v", u, err)
		}
	}
}
func TestBillingVideoActualDurationAndTokenPresence(t *testing.T) {
	p := model.ModelCost{Model: "video", Type: model.AIModelTypeVideo, Video: &model.VideoModelPrice{Unit: "second", Rules: []model.VideoPriceRule{{Size: "720p", Audio: "any", Credits: 3}, {Size: "720p", Audio: "on", Credits: 4}}}}
	q, reserve, err := QuoteModelBilling(p, []byte(`{"size":"1280x720","generate_audio":true,"seconds":"2.25"}`), "application/json")
	if err != nil || reserve != 9 {
		t.Fatalf("video quote: %+v %d %v", q, reserve, err)
	}
	u, err := ParseBillingUsage(p.Type, []byte(`{"status":"completed","duration":"1.125","resolution":"720p","generate_audio":true}`), "application/json")
	if err != nil {
		t.Fatal(err)
	}
	actual, err := CalculateModelBilling(p, q, u)
	if err != nil || actual != 5 {
		t.Fatalf("actual duration: %d %v", actual, err)
	}
	if _, err = ParseBillingUsage(p.Type, []byte(`{"status":"queued","duration":4}`), "application/json"); err == nil {
		t.Fatal("queued video billable")
	}
	for _, raw := range []string{`{"video_url":"https://output/video.mp4"}`, `{"response":{"generatedVideos":[{"video":{"uri":"https://output/native.mp4"}}]}}`} {
		syncUsage, e := ParseBillingUsage(p.Type, []byte(raw), "application/json")
		if e != nil || !syncUsage.Reported {
			t.Fatalf("synchronous video output: %+v %v", syncUsage, e)
		}
		if _, e = CalculateModelBilling(p, q, syncUsage); e == nil {
			t.Fatal("synchronous output fabricated actual duration")
		}
	}
	for _, raw := range []string{`{"input":{"video_url":"https://input/reference.mp4"}}`, `{"reference_video_url":"https://input/reference.mp4"}`, `{"status":"queued","video_url":"https://output/preview.mp4"}`} {
		if _, e := ParseBillingUsage(p.Type, []byte(raw), "application/json"); e == nil {
			t.Fatalf("nonfinal/reference video treated as final: %s", raw)
		}
	}
	if _, err = CalculateModelBilling(p, q, model.BillingUsage{Reported: true}); err == nil {
		t.Fatal("request duration substituted for actual")
	}
	u.Size = "1080p"
	if _, err = CalculateModelBilling(p, q, u); err == nil {
		t.Fatal("contradictory actual spec accepted")
	}
	p.Video.Unit = "token"
	p.Video.TokenField = "total"
	p.ReserveCredits = 10
	u, err = ParseBillingUsage(p.Type, []byte(`{"status":"completed","usage":{"total_tokens":1000001}}`), "application/json")
	if err != nil || !u.TotalTokensReported || u.OutputTokensReported {
		t.Fatalf("token presence %+v %v", u, err)
	}
	actual, err = CalculateModelBilling(p, q, u)
	if err != nil || actual != 5 {
		t.Fatalf("total video tokens: %d %v", actual, err)
	}
	p.Video.TokenField = "output"
	if _, err = CalculateModelBilling(p, q, u); err == nil {
		t.Fatal("missing selected output tokens became zero")
	}
	for _, seconds := range []string{"-1", "0.0001", "9223372036854775807", "nope"} {
		if _, _, err = QuoteModelBilling(p, []byte(fmt.Sprintf(`{"size":"720p","seconds":%q}`, seconds)), "application/json"); err == nil {
			t.Fatalf("bad duration accepted: %s", seconds)
		}
	}
}
func TestBillingWan3NestedResolution(t *testing.T) {
	p := model.ModelCost{Model: "wan3.0-video", Type: model.AIModelTypeVideo, Video: &model.VideoModelPrice{Unit: "second", Rules: []model.VideoPriceRule{{Size: "480p", Audio: "any", Credits: 6}, {Size: "720p", Audio: "any", Credits: 12}, {Size: "1080p", Audio: "any", Credits: 24}}}}
	for _, tc := range []struct {
		body    string
		size    string
		reserve int
	}{
		{`{"model":"wan3.0-video","seconds":5,"metadata":{"parameters":{"resolution":"480P","ratio":"16:9"}}}`, "480p", 30},
		{`{"model":"wan3.0-video","seconds":5,"metadata":{"parameters":{"resolution":"720P"}}}`, "720p", 60},
		{`{"model":"wan3.0-video","seconds":5,"metadata":{"parameters":{"resolution":"1080P"}}}`, "1080p", 120},
		{`{"seconds":5,"resolution":"720P","metadata":{"parameters":{"resolution":"1080P"}}}`, "720p", 60},
	} {
		q, reserve, err := QuoteModelBilling(p, []byte(tc.body), "application/json")
		if err != nil || q.Size != tc.size || reserve != tc.reserve {
			t.Fatalf("quote %s: size=%s reserve=%d err=%v", tc.body, q.Size, reserve, err)
		}
	}
	if _, _, err := QuoteModelBilling(p, []byte(`{"seconds":5,"metadata":{"parameters":{"resolution":"4K"}}}`), "application/json"); err == nil {
		t.Fatal("unpriced nested resolution accepted")
	}
}

func TestBillingCaptureSplitSSEBoundedAndNativeFallback(t *testing.T) {
	payload := "data: {\"choices\":[{\"delta\":{\"content\":\"" + strings.Repeat("x", billingUsageCaptureLimit+1) + "\"}}]}\n\n" +
		"event: response.completed\r\ndata: {\"response\":{\"usage\":{\"input_tokens\":9,\"output_tokens\":4,\"input_tokens_details\":{\"cached_tokens\":3}}}}\r\n\r\ndata: [DONE]\n\n"
	for _, chunk := range []int{1, 7, 1024} {
		c := NewBillingUsageCapture(model.AIModelTypeText)
		for start := 0; start < len(payload); start += chunk {
			_, _ = c.Write([]byte(payload[start:min(start+chunk, len(payload))]))
		}
		u, err := c.Usage()
		if err != nil || u.InputTokens != 9 || u.CachedInputTokens != 3 {
			t.Fatalf("split %d: %+v %v", chunk, u, err)
		}
		if len(c.line)+len(c.event)+len(c.native) > billingUsageCaptureLimit {
			t.Fatal("capture retained unbounded body")
		}
	}
	c := NewBillingUsageCapture(model.AIModelTypeText)
	_, _ = c.Write([]byte(`{"usageMetadata":{"promptTokenCount":2,"candidatesTokenCount":3}}`))
	u, err := c.Usage()
	if err != nil || u.OutputTokens != 3 {
		t.Fatalf("native fallback %+v %v", u, err)
	}
	c = NewBillingUsageCapture(model.AIModelTypeText)
	_, _ = c.Write([]byte("data: {\"usage\":{\"prompt_tokens\":1,\"completion_tokens\":2}}\n\ndata: {\"usage\":{\"prompt_tokens\":1}}\n\n"))
	if _, err = c.Usage(); err == nil {
		t.Fatal("partial final usage reused stale complete usage")
	}
}
func TestBillingTypedValidationAndExplicitFreeAudio(t *testing.T) {
	p := model.ModelCost{Model: "audio", Type: model.AIModelTypeAudio, Audio: &model.RequestModelPrice{Credits: 3}}
	q, reserve, err := QuoteModelBilling(p, []byte(`{"input":"hello"}`), "application/json")
	if err != nil || reserve != 3 {
		t.Fatalf("audio quote %d %v", reserve, err)
	}
	u, err := ParseBillingUsage(p.Type, []byte("RIFFaudio"), "audio/wav")
	if err != nil {
		t.Fatal(err)
	}
	actual, err := CalculateModelBilling(p, q, u)
	if err != nil || actual != 3 {
		t.Fatalf("audio settlement %d %v", actual, err)
	}
	p.Audio.Credits = 0
	actual, err = CalculateModelBilling(p, q, u)
	if err != nil || actual != 0 {
		t.Fatalf("explicit free %d %v", actual, err)
	}
	if _, err = CalculateModelBilling(p, q, model.BillingUsage{}); err == nil {
		t.Fatal("free configuration hid missing usage")
	}
	image := model.ModelCost{Model: "img", Type: model.AIModelTypeImage, Image: &model.ImageModelPrice{Rules: []model.ImagePriceRule{{Size: "AUTO", Quality: "auto"}, {Size: "auto", Quality: " AUTO "}}}}
	if ValidateModelCost(image) == nil {
		t.Fatal("duplicate normalized image tiers accepted")
	}
	image.Image.Rules = image.Image.Rules[:1]
	image.Image.Rules[0].Credits = -1
	normalized := normalizePublicSetting(model.PublicSetting{ModelChannel: model.PublicModelChannelSetting{ModelCosts: []model.ModelCost{image}}})
	if normalized.ModelChannel.ModelCosts[0].Image.Rules[0].Credits != -1 {
		t.Fatal("normalization silently made invalid price free")
	}
	text := billingTestTextPrice()
	text.ReserveCredits = 0
	if ValidateModelCost(text) == nil {
		t.Fatal("paid token model without reserve accepted")
	}
	if ValidateModelCost(model.ModelCost{Model: "unset", Type: model.AIModelTypeImage}) == nil {
		t.Fatal("absent price accepted")
	}
}
