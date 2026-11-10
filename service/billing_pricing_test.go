package service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"mime/multipart"
	"strings"
	"testing"

	"github.com/CrowWizard/canvas/model"
)

func billingTestTextPrice() model.ModelCost {
	return model.ModelCost{Model: "typed-model", Type: model.AIModelTypeText, Text: &model.TextModelPrice{InputCredits: 1000000, OutputCredits: 2000000, CachedInputCredits: 100000}}
}

func TestBillingImageUnits(t *testing.T) {
	for _, unit := range []string{"request", "image", ""} {
		var price model.ModelCost
		raw := fmt.Sprintf(`{"model":"image","type":"image","image":{"unit":%q,"rules":[{"size":"auto","quality":"auto","credits":12}]}}`, unit)
		if err := json.Unmarshal([]byte(raw), &price); err != nil {
			t.Fatal(err)
		}
		quote, reserve, err := QuoteModelBilling(price, []byte(`{"n":4}`), "application/json")
		want := 48
		if unit == "request" {
			want = 12
		}
		if err != nil || reserve != want || quote.Count != 4 {
			t.Fatalf("unit %q quote = %d, count = %d, error = %v", unit, reserve, quote.Count, err)
		}
		for _, images := range []int{0, 1, 4} {
			wantActual := images * 12
			if unit == "request" && images > 0 {
				wantActual = 12
			}
			actual, err := CalculateModelBilling(price, quote, model.BillingUsage{Reported: true, Images: images})
			if err != nil || actual != wantActual {
				t.Fatalf("unit %q images %d = %d, want %d: %v", unit, images, actual, wantActual, err)
			}
		}
	}
}

func TestBillingImageUnitValidationAndSnapshot(t *testing.T) {
	price := model.ModelCost{Model: "image", Type: model.AIModelTypeImage,
		Image: &model.ImageModelPrice{Unit: "request", Rules: []model.ImagePriceRule{
			{Size: "auto", Quality: "auto", Credits: 12},
		}},
	}
	raw, err := json.Marshal(price)
	if err != nil {
		t.Fatal(err)
	}
	var snapshot model.ModelCost
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		t.Fatal(err)
	}
	price.Image.Unit = "image"
	actual, err := CalculateModelBilling(snapshot, model.BillingRequest{}, model.BillingUsage{Reported: true, Images: 4})
	if err != nil || actual != 12 {
		t.Fatalf("snapshot charge = %d: %v", actual, err)
	}
	price.Image.Unit = "invalid"
	if err := ValidateModelCost(price); err == nil {
		t.Fatal("invalid image unit accepted")
	}
	if _, _, err := QuoteModelBilling(price, []byte(`{}`), "application/json"); err == nil {
		t.Fatal("invalid image unit quoted")
	}
	if _, err := CalculateModelBilling(snapshot, model.BillingRequest{}, model.BillingUsage{Reported: true, Images: -1}); err == nil {
		t.Fatal("negative image usage accepted")
	}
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
	if _, fallback, e := QuoteModelBilling(p, []byte(`{"size":"unknown","quality":"high"}`), "application/json"); e != nil || fallback != 2 {
		t.Fatalf("generic image fallback: %d %v", fallback, e)
	}
	for _, raw := range []string{`{"candidates":[{"content":{"parts":[{"inlineData":{"mimeType":"image/png","data":"AA=="}},{"text":"not another image"}]}}]}`, `{"predictions":[{"bytesBase64Encoded":"AA=="}]}`} {
		u, err = ParseBillingUsage(p.Type, []byte(raw), "application/json")
		if err != nil || u.Images != 1 {
			t.Fatalf("native image: %+v %v", u, err)
		}
	}
}

func TestBillingImageWildcardPriority(t *testing.T) {
	rules := []model.ImagePriceRule{
		{Size: "auto", Quality: "auto", Credits: 2},
		{Size: "auto", Quality: "high", Credits: 3},
		{Size: "1024x1024", Quality: "auto", Credits: 5},
		{Size: "1024x1024", Quality: "high", Credits: 0},
	}
	for rotation := range rules {
		ordered := append(append([]model.ImagePriceRule{}, rules[rotation:]...), rules[:rotation]...)
		p := model.ModelCost{Model: "image", Type: model.AIModelTypeImage, Image: &model.ImageModelPrice{Rules: ordered}}
		for _, tc := range []struct {
			size, quality string
			want          int
		}{
			{"1024x1024", "high", 0},
			{"1024x1024", "medium", 5},
			{"1536x1024", "high", 3},
			{"21:9", "low", 2},
			{"auto", "auto", 2},
			{"auto", "high", 3},
			{"1024x1024", "auto", 5},
		} {
			body := []byte(fmt.Sprintf(`{"size":%q,"quality":%q,"n":2}`, tc.size, tc.quality))
			q, reserve, err := QuoteModelBilling(p, body, "application/json")
			if err != nil || reserve != tc.want*2 {
				t.Fatalf("order %d quote %+v: %d %v", rotation, tc, reserve, err)
			}
			actual, err := CalculateModelBilling(p, q, model.BillingUsage{Reported: true, Images: 2})
			if err != nil || actual != reserve {
				t.Fatalf("order %d settlement %+v: %d %v", rotation, tc, actual, err)
			}
		}
	}
	// Crossing single-dimension overrides prefer size, regardless of storage order.
	p := model.ModelCost{Model: "image", Type: model.AIModelTypeImage, Image: &model.ImageModelPrice{Rules: rules[:3]}}
	if rate, err := imageBillingRate(p, "1024x1024", "high"); err != nil || rate != 5 {
		t.Fatalf("size override priority: %d %v", rate, err)
	}
	p.Image.Rules = rules[3:]
	for _, body := range []string{`{}`, `{"size":"21:9","quality":"high"}`, `{"size":"1024x1024","quality":"auto"}`} {
		if _, _, err := QuoteModelBilling(p, []byte(body), "application/json"); err == nil {
			t.Fatalf("unmatched quote accepted: %s", body)
		}
	}
	if _, err := CalculateModelBilling(p, model.BillingRequest{Size: "auto", Quality: "auto"}, model.BillingUsage{Reported: true, Images: 1}); err == nil {
		t.Fatal("unmatched settlement accepted")
	}
}

func TestBillingVideoWildcardPriority(t *testing.T) {
	rules := []model.VideoPriceRule{
		{Size: "auto", Audio: "any", Credits: 2},
		{Size: "auto", Audio: "on", Credits: 3},
		{Size: "720p", Audio: "any", Credits: 5},
		{Size: "720p", Audio: "on", Credits: 0},
	}
	for rotation := range rules {
		ordered := append(append([]model.VideoPriceRule{}, rules[rotation:]...), rules[:rotation]...)
		p := model.ModelCost{Model: "video", Type: model.AIModelTypeVideo, Video: &model.VideoModelPrice{Unit: "second", Rules: ordered}}
		for _, tc := range []struct {
			size, audio string
			want        int
		}{
			{"1280x720", "true", 0},
			{"720p", "false", 5},
			{"1080p", "true", 3},
			{"1080p", "false", 2},
			{"auto", "true", 3},
			{"auto", `"any"`, 2},
			{"720p", `"any"`, 5},
		} {
			body := []byte(fmt.Sprintf(`{"size":%q,"generate_audio":%s,"seconds":2}`, tc.size, tc.audio))
			q, reserve, err := QuoteModelBilling(p, body, "application/json")
			if err != nil || reserve != tc.want*2 {
				t.Fatalf("order %d quote %+v: %d %v", rotation, tc, reserve, err)
			}
			actual, err := CalculateModelBilling(p, q, model.BillingUsage{Reported: true, DurationMillis: 2000})
			if err != nil || actual != reserve {
				t.Fatalf("order %d settlement %+v: %d %v", rotation, tc, actual, err)
			}
		}
	}
	p := model.ModelCost{Model: "video", Type: model.AIModelTypeVideo, Video: &model.VideoModelPrice{Unit: "request", Rules: rules[:3]}}
	if rate, err := videoBillingRate(p, "720p", "on", "any"); err != nil || rate != 5 {
		t.Fatalf("size override priority: %d %v", rate, err)
	}
	p.Video.Rules = rules[3:]
	for _, body := range []string{`{}`, `{"size":"1080p","generate_audio":true}`, `{"size":"720p"}`} {
		if _, _, err := QuoteModelBilling(p, []byte(body), "application/json"); err == nil {
			t.Fatalf("unmatched quote accepted: %s", body)
		}
	}
	if _, err := CalculateModelBilling(p, model.BillingRequest{Size: "auto", Audio: "any"}, model.BillingUsage{Reported: true}); err == nil {
		t.Fatal("unmatched settlement accepted")
	}
}

func TestBillingSingleGenericRuleQuoteAndSettlement(t *testing.T) {
	for _, credits := range []int{0, 7} {
		image := model.ModelCost{Model: "image", Type: model.AIModelTypeImage, Image: &model.ImageModelPrice{Rules: []model.ImagePriceRule{{Size: "auto", Quality: "auto", Credits: credits}}}}
		for _, body := range []string{`{"size":"4096x2048","quality":"ultra","n":2}`, `{"size":"21:9","quality":"custom","n":2}`, `{"n":2}`} {
			q, reserve, err := QuoteModelBilling(image, []byte(body), "application/json")
			if err != nil || reserve != credits*2 {
				t.Fatalf("generic image quote %s: %d %v", body, reserve, err)
			}
			usage := model.BillingUsage{Reported: true, Images: 2, Size: q.Size, Quality: q.Quality}
			if q.Size == "auto" {
				usage.Size, usage.Quality = "4096x2048", "ultra"
			}
			actual, err := CalculateModelBilling(image, q, usage)
			if err != nil || actual != reserve {
				t.Fatalf("generic image settlement: %d %v", actual, err)
			}
		}
		video := model.ModelCost{Model: "video", Type: model.AIModelTypeVideo, Video: &model.VideoModelPrice{Unit: "request", Rules: []model.VideoPriceRule{{Size: "auto", Audio: "any", Credits: credits}}}}
		for _, body := range []string{`{"size":"4k","generate_audio":true}`, `{"size":"1920x1080","generate_audio":false}`, `{}`} {
			q, reserve, err := QuoteModelBilling(video, []byte(body), "application/json")
			if err != nil || reserve != credits {
				t.Fatalf("generic video quote %s: %d %v", body, reserve, err)
			}
			actual, err := CalculateModelBilling(video, q, model.BillingUsage{Reported: true})
			if err != nil || actual != reserve {
				t.Fatalf("generic video settlement: %d %v", actual, err)
			}
		}
	}
}

func TestBillingGenericFrozenSnapshotKeepsQuotedRateAndUsesActualUsage(t *testing.T) {
	image := model.ModelCost{Model: "image", Type: model.AIModelTypeImage, Image: &model.ImageModelPrice{Rules: []model.ImagePriceRule{
		{Size: "auto", Quality: "auto", Credits: 3},
		{Size: "1024x1024", Quality: "high", Credits: 9},
	}}}
	video := model.ModelCost{Model: "video", Type: model.AIModelTypeVideo, Video: &model.VideoModelPrice{Unit: "second", Rules: []model.VideoPriceRule{
		{Size: "auto", Audio: "any", Credits: 5},
		{Size: "1080p", Audio: "on", Credits: 11},
	}}}
	for _, tc := range []struct {
		name            string
		price           model.ModelCost
		body, response  string
		reserve, actual int
	}{
		{"image-arbitrary", image, `{"size":"21:9","quality":"ultra","n":3}`, `{"size":"21:9","quality":"ultra","data":[{"url":"https://output/one"},{"b64_json":"AA=="},{"error":{"message":"failed"}}]}`, 9, 6},
		{"image-omitted", image, `{"n":3}`, `{"size":"1024x1024","quality":"high","data":[{"url":"https://output/one"},{"b64_json":"AA=="},{"error":{"message":"failed"}}]}`, 9, 6},
		{"image-exact", image, `{"size":"1024x1024","quality":"high","n":3}`, `{"size":"1024x1024","quality":"high","data":[{"url":"https://output/one"},{"b64_json":"AA=="},{"error":{"message":"failed"}}]}`, 27, 18},
		{"video-arbitrary", video, `{"size":"4k","generate_audio":false,"seconds":2.25}`, `{"status":"completed","size":"4k","generate_audio":false,"duration":1.125}`, 12, 6},
		{"video-omitted", video, `{"seconds":2.25}`, `{"status":"completed","size":"1080p","generate_audio":true,"duration":1.125}`, 12, 6},
		{"video-exact", video, `{"size":"1080p","generate_audio":true,"seconds":2.25}`, `{"status":"completed","size":"1080p","generate_audio":true,"duration":1.125}`, 25, 13},
	} {
		t.Run(tc.name, func(t *testing.T) {
			live := normalizeModelPrice(tc.price)
			request, reserve, err := QuoteModelBilling(live, []byte(tc.body), "application/json")
			if err != nil || reserve != tc.reserve {
				t.Fatalf("quote: %+v, reserve=%d, error=%v", request, reserve, err)
			}
			pricingJSON, err := json.Marshal(live)
			if err != nil {
				t.Fatal(err)
			}
			requestJSON, err := json.Marshal(request)
			if err != nil {
				t.Fatal(err)
			}
			charge := model.BillingCharge{ReservedCredits: reserve, PricingJSON: string(pricingJSON), RequestJSON: string(requestJSON)}
			// A live settings edit cannot replace either snapshot on the frozen charge.
			if live.Image != nil {
				for i := range live.Image.Rules {
					live.Image.Rules[i].Credits = 1000
				}
			} else {
				for i := range live.Video.Rules {
					live.Video.Rules[i].Credits = 1000
				}
			}
			var frozen model.ModelCost
			var quoted model.BillingRequest
			if err := json.Unmarshal([]byte(charge.PricingJSON), &frozen); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal([]byte(charge.RequestJSON), &quoted); err != nil {
				t.Fatal(err)
			}
			usage, err := ParseBillingUsage(frozen.Type, []byte(tc.response), "application/json")
			if err != nil {
				t.Fatal(err)
			}
			// Omitted request specs keep the generic rate even when actual specs
			// match an exact override; only output count or duration changes the fee.
			actual, err := CalculateModelBilling(frozen, quoted, usage)
			if err != nil || actual != tc.actual {
				t.Fatalf("frozen settlement=%d, want=%d, error=%v", actual, tc.actual, err)
			}
			changed, err := CalculateModelBilling(live, quoted, usage)
			if err != nil || changed == actual {
				t.Fatalf("live-price edit did not distinguish the frozen snapshot: %d, error=%v", changed, err)
			}
		})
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
	if ValidateModelCost(model.ModelCost{Model: "unset", Type: model.AIModelTypeImage}) == nil {
		t.Fatal("absent price accepted")
	}
}
