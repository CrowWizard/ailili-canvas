package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"

	"github.com/CrowWizard/canvas/model"
)

func videoTestRule(t *testing.T, name string) model.VideoCapability {
	t.Helper()
	rule, err := videoCapabilityTemplate(name)
	if err != nil {
		t.Fatal(err)
	}
	return rule
}

func TestVideoCapabilityConfiguration(t *testing.T) {
	for _, name := range []string{"wan3.0-openai", "seedance-2.0-openai", "seedance-2.0-fast-openai",
		"seedance-2.0-mini-openai", "seedance-2.5-openai"} {
		rule, err := parseVideoCapability(`{"video":{"template":"` + name + `"}}`)
		if err != nil || rule == nil {
			t.Fatalf("template %s: %v", name, err)
		}
		raw, _ := json.Marshal(map[string]any{"video": rule})
		if _, err := parseVideoCapability(string(raw)); err != nil {
			t.Fatalf("roundtrip %s: %v", name, err)
		}
	}
	valid := model.AIModel{ModelType: model.AIModelTypeVideo, Capabilities: `{"imageOperations":{"keep":true},"video":{"template":"wan3.0-openai","inputs":{"reference_image":{"maxCount":3}},"output":{"maxSeconds":12}}}`}
	if err := normalizeModelCapabilities(&valid); err != nil {
		t.Fatal(err)
	}
	rule, err := parseVideoCapability(valid.Capabilities)
	if err != nil || rule.Inputs["reference_image"].MaxCount != 3 || rule.Inputs["reference_image"].MaxBytes != 20_000_000 ||
		rule.Output.MaxSeconds != 12 || !strings.Contains(valid.Capabilities, `"keep":true`) {
		t.Fatalf("partial merge lost defaults or unrelated capabilities: %s %v", valid.Capabilities, err)
	}
	for _, raw := range []string{
		`[]`, `null`, `{"video":null}`, `{"video":{}}`, `{"video":{"template":"missing"}}`,
		`{"video":{"template":"wan3.0-openai","output":{"typo":3}}}`,
		`{"video":{"template":"wan3.0-openai","inputs":{"reference_image":{"maxCount":11}}}}`,
		`{"video":{"template":"seedance-2.5-openai","inputs":{"reference_audio":{"maxCount":1}}}}`,
		`{"video":{"template":"wan3.0-openai","output":{"resolutions":["4k"]}}}`,
		`{"video":{"template":"wan3.0-openai","output":{"minSeconds":1}}}`,
		`{"video":{"template":"wan3.0-openai","output":{"minSeconds":12,"maxSeconds":10}}}`,
		`{"video":{"template":"wan3.0-openai","inputs":{"reference_video":{"maxSeconds":0}}}}`,
		`{"video":{"template":"wan3.0-openai","inputs":{"reference_video":{"maxCount":-1}}}}`,
		`{"video":{"template":"wan3.0-openai","output":null}}`,
		`{"video":{"template":"wan3.0-openai","combinations":{"framesExclusiveWithReferences":false}}}`,
	} {
		if _, err := parseVideoCapability(raw); err == nil {
			t.Errorf("invalid config accepted: %s", raw)
		}
	}
	if _, err := SaveAdminAIModel(model.AIModel{ModelID: "bad", ModelType: model.AIModelTypeVideo, Capabilities: `{"video":null}`}); err == nil ||
		!strings.Contains(err.Error(), "video") {
		t.Fatalf("invalid configuration reached database: %v", err)
	}
	text := model.AIModel{ModelType: model.AIModelTypeText, Capabilities: `{"video":{"template":"wan3.0-openai"}}`}
	if normalizeModelCapabilities(&text) == nil {
		t.Fatal("text model accepted video limits")
	}
}

func TestVideoCapabilityRequestBoundaries(t *testing.T) {
	wan := videoTestRule(t, "wan3.0-openai")
	seed := videoTestRule(t, "seedance-2.0-openai")
	for _, tc := range []struct {
		body string
		rule *model.VideoCapability
		fail bool
	}{
		{`{"seconds":2,"metadata":{"parameters":{"resolution":"720P","ratio":"16:9"}}}`, &wan, false},
		{`{"seconds":"30"}`, &wan, false}, {`{"seconds":-1}`, &wan, false},
		{`{"seconds":1}`, &wan, true}, {`{"seconds":0}`, &wan, true}, {`{"seconds":31}`, &wan, true},
		{`{"seconds":2.5}`, &wan, true}, {`{"seconds":-2}`, &wan, true}, {`{"seconds":"NaN"}`, &wan, true},
		{`{"seconds":5,"duration":6}`, &wan, true}, {`{"size":"4k"}`, &wan, true},
		{`{"metadata":{"parameters":{"resolution":"4K"}}}`, &wan, true},
		{`{"metadata":{"input":{"media":[{"type":"first_frame","url":"https://example.test/a"},{"type":"reference_image","url":"https://example.test/b"}]}}}`, &wan, true},
		{`{"images":["a"],"input_video":"b"}`, &wan, false},
		{`{"content":[{"type":"audio_url","audio_url":{"url":"https://example.test/a"}}]}`, &seed, true},
		{`{"metadata":{"input":{"media":[{"type":"reference_audio","url":"https://example.test/a"}]}}}`, &seed, true},
		{`{"metadata":{"input":{"media":[{"type":"file","url":"https://example.test/a"}]}}}`, &wan, true},
		{`{"content":[{"type":"image_url","image_url":{"url":"a"},"role":"last_frame"}]}`, &seed, true},
		{`{"size":"1280x728","resolution":"720p"}`, &wan, false},
		{`{"size":"1280x720","resolution":"1080p"}`, &wan, true},
		{`{"size":"3840x2160"}`, &wan, true},
	} {
		err := validateVideoRequest(tc.rule, []byte(tc.body), "application/json")
		if (err != nil) != tc.fail {
			t.Errorf("body=%s error=%v want fail=%v", tc.body, err, tc.fail)
		}
	}
	fields := map[string]any{"images": make([]string, 11)}
	for i := range fields["images"].([]string) {
		fields["images"].([]string)[i] = "https://example.test/image"
	}
	raw, _ := json.Marshal(fields)
	if validateVideoRequest(&wan, raw, "application/json") == nil {
		t.Fatal("eleven Wan images accepted")
	}
	spec, err := inspectVideoRequest(&seed, []byte(`{"input_video":"v","images":["a","b"],"content":[{"type":"image_url","image_url":{"url":"c"},"role":"reference_image"}]}`), "application/json")
	if err != nil || len(spec.References) != 4 {
		t.Fatalf("duplicate or lost role counts: %+v %v", spec, err)
	}
}

func TestVideoCapabilityMultipart(t *testing.T) {
	rule := videoTestRule(t, "seedance-2.5-openai")
	var buffer bytes.Buffer
	writer := multipart.NewWriter(&buffer)
	_ = writer.WriteField("seconds", "6")
	_ = writer.WriteField("metadata", `{"input":{"media":[{"type":"reference_audio","url":"a"}]}}`)
	_ = writer.Close()
	if validateVideoRequest(&rule, buffer.Bytes(), writer.FormDataContentType()) == nil {
		t.Fatal("multipart metadata bypassed reference audio rejection")
	}
	buffer.Reset()
	writer = multipart.NewWriter(&buffer)
	_ = writer.WriteField("seconds", "6")
	for range 2 {
		file, _ := writer.CreateFormFile("input_reference[]", "image.png")
		_, _ = file.Write([]byte("file"))
	}
	_ = writer.Close()
	fields, err := videoRequestFields(buffer.Bytes(), writer.FormDataContentType())
	if err != nil || len(fields["input_reference"].([]any)) != 2 {
		t.Fatalf("lost repeated files: %v", err)
	}
}

func videoTestPNG(t *testing.T, width, height int, transparent bool) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	if !transparent {
		for y := 0; y < height; y++ {
			for x := 0; x < width; x++ {
				img.SetNRGBA(x, y, color.NRGBA{R: 40, A: 255})
			}
		}
	}
	var data bytes.Buffer
	if err := png.Encode(&data, img); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func TestVideoCapabilityRealImageAndSizeLimits(t *testing.T) {
	rule := videoTestRule(t, "wan3.0-openai")
	for _, tc := range []struct {
		width, height     int
		transparent, fail bool
	}{
		{240, 240, false, false}, {239, 240, false, false}, {1920, 240, false, false},
		{1921, 240, false, false}, {240, 240, true, false},
	} {
		data := videoTestPNG(t, tc.width, tc.height, tc.transparent)
		body, _ := json.Marshal(map[string]any{"images": []string{"data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(data)}})
		err := validateVideoRequestMedia(context.Background(), &rule, CanvasMediaRequest{Body: body, ContentType: "application/json"})
		if (err != nil) != tc.fail {
			t.Errorf("%+v err=%v", tc, err)
		}
	}
	if _, err := videoDataURL("data:image/png;base64,"+base64.StdEncoding.EncodeToString([]byte("four")), 3); err == nil {
		t.Fatal("Base64 byte limit ignored")
	}
	if _, err := readVideoReferenceLimit(strings.NewReader("four"), 3); err == nil {
		t.Fatal("stream overflow ignored")
	}
	if _, err := readRemoteVideoReference(context.Background(), "http://127.0.0.1/image", 100); err == nil {
		t.Fatal("SSRF loopback allowed")
	}
}

func TestVideoCapabilitySnapshotAndChannelIdentity(t *testing.T) {
	rule := videoTestRule(t, "wan3.0-openai")
	rule.Output.MaxSeconds = 8
	raw, _ := json.Marshal(rule)
	decoded, err := decodeVideoCapabilitySnapshot(string(raw))
	if err != nil || decoded.Output.MaxSeconds != 8 {
		t.Fatal("snapshot reset to template", err)
	}
	channel := model.ModelChannel{Protocol: "newapi", Models: []string{"wan3.0-video"}, ModelAliases: map[string]string{"wan3.0-video": "premium"}}
	if checkVideoCapabilityChannel(decoded, channel, "premium") != nil {
		t.Fatal("platform alias confused with upstream")
	}
	channel.Models = []string{"seedance-2.5"}
	channel.ModelAliases = map[string]string{"seedance-2.5": "premium"}
	if checkVideoCapabilityChannel(decoded, channel, "premium") == nil {
		t.Fatal("wrong template channel accepted")
	}
	for _, invalid := range []string{`{}`, `{"version":2}`, string(raw) + `{}`} {
		if _, err := decodeVideoCapabilitySnapshot(invalid); err == nil {
			t.Fatal("bad snapshot accepted")
		}
	}
	unknown, err := resolveVideoRequestCapability(CanvasMediaRequest{BYOK: true, Model: "video"})
	if err != nil || unknown != nil {
		t.Fatal("unknown BYOK acquired database dependency", err)
	}
	rule2, err := resolveVideoRequestCapability(CanvasMediaRequest{BYOK: true, Model: "seedance-2.5"})
	if err != nil || rule2.Inputs["reference_audio"].MaxCount != 0 {
		t.Fatal("native Ark audio leaked into OpenAI template", err)
	}
}

func TestVideoCapabilityRejectsBeforeBillingAndProvider(t *testing.T) {
	canvasAgentDiagnosticTestLogs(t)
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls++; w.WriteHeader(500) }))
	defer server.Close()
	rule := videoTestRule(t, "wan3.0-openai")
	raw, _ := json.Marshal(rule)
	_, status, _, billing, err := ExecuteCanvasMediaRequest(context.Background(), CanvasMediaRequest{
		User: model.AuthUser{ID: "test-user"}, Model: "premium", Endpoint: "/videos",
		Channel: model.ModelChannel{BaseURL: server.URL, Models: []string{"wan3.0-video"},
			ModelAliases: map[string]string{"wan3.0-video": "premium"}}, VideoCapabilityJSON: string(raw),
		Body: []byte(`{"seconds":31}`), ContentType: "application/json",
	})
	if err == nil || status != 400 || billing != nil || calls != 0 {
		t.Fatalf("status=%d bill=%v calls=%d err=%v", status, billing, calls, err)
	}
	if len(canvasAgentDiagnosticTestLogSink) != 1 || !strings.Contains(canvasAgentDiagnosticTestLogSink[0].Metadata, `"upstreamRequestSent":false`) {
		t.Fatal("local failure logging changed")
	}
}

func TestVideoCapabilityProbeAndDurationBoundaries(t *testing.T) {
	rule := videoTestRule(t, "wan3.0-openai")
	limit := rule.Inputs["reference_video"]
	facts := videoMediaFacts{Format: "mp4", Width: 240, Height: 240, Seconds: 15, FPS: 16}
	if err := validateVideoMediaFacts(limit, facts, 100_000_000); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*videoMediaFacts){
		func(v *videoMediaFacts) { v.Seconds = 15.01 }, func(v *videoMediaFacts) { v.Seconds = 0 },
	} {
		bad := facts
		change(&bad)
		if validateVideoMediaFacts(limit, bad, 10) == nil {
			t.Fatalf("bad media accepted %+v", bad)
		}
	}
	if err := validateVideoMediaFacts(limit,
		videoMediaFacts{Format: "webm", Width: 2, Height: 0, Seconds: 8, FPS: 1}, 10); err != nil {
		t.Fatal("format, dimensions or FPS were checked locally", err)
	}
	if validateVideoMediaFacts(limit, facts, 100_000_001) == nil {
		t.Fatal("byte boundary ignored")
	}
	if _, err := parseVideoReferenceProbe([]byte(`{"streams":[{"codec_type":"video","width":240,"height":240,"avg_frame_rate":"16/1","duration":"1"}],"format":{"duration":"1"}}`), "video/mp4"); err != nil {
		t.Fatal(err)
	}
	if _, err := parseVideoReferenceProbe([]byte(`{"streams":[{"codec_type":"video","duration":"NaN"}],"format":{"duration":"NaN"}}`), "video/mp4"); err == nil {
		t.Fatal("nonfinite probe accepted")
	}
}

func TestVideoCapabilityActualVideoProbe(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("FFmpeg not installed")
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("FFprobe not installed")
	}
	data, err := exec.Command("ffmpeg", "-nostdin", "-v", "error", "-f", "lavfi", "-i", "color=c=black:s=240x240:r=16",
		"-t", "1", "-an", "-c:v", "mpeg4", "-movflags", "frag_keyframe+empty_moov", "-f", "mp4", "pipe:1").Output()
	if err != nil {
		t.Fatal(err)
	}
	facts, err := videoReferenceFacts(context.Background(), data)
	if err != nil || facts.Width != 240 || facts.Height != 240 || facts.Seconds != 1 || facts.FPS != 16 {
		t.Fatalf("%+v %v", facts, err)
	}
	rule := videoTestRule(t, "wan3.0-openai")
	value := "data:video/mp4;base64," + base64.StdEncoding.EncodeToString(data)
	for _, tc := range []struct {
		seconds int
		copies  int
		fail    bool
	}{{29, 1, false}, {30, 1, true}, {10, 16, true}} {
		refs := make([]string, tc.copies)
		for i := range refs {
			refs[i] = value
		}
		body, _ := json.Marshal(map[string]any{"seconds": tc.seconds, "reference_videos": refs})
		err := validateVideoRequestMedia(context.Background(), &rule, CanvasMediaRequest{Body: body, ContentType: "application/json"})
		if (err != nil) != tc.fail {
			t.Fatalf("%+v %v", tc, err)
		}
	}
}

func TestVideoCapabilityParameterBypasses(t *testing.T) {
	rule := videoTestRule(t, "seedance-2.0-openai")
	for _, body := range []string{
		`{"prompt":"scene --dur 100"}`, `{"content":[{"type":"text","text":"scene --rs 4k"}]}`,
		`{"frames":10000}`, `{"parameters":{"audio":true},"generate_audio":false}`,
		`{"reference_images":[42]}`, `{"reference_images":[null]}`,
		`{"content":[{"type":"unknown_media","dataUrl":"a"}]}`,
		`{"content":[{"type":"image_url","image_url":{}}]}`,
		`{"first_frame":"a","images":["b"]}`, `{"last_frame":"b"}`,
	} {
		if err := validateVideoRequest(&rule, []byte(body), "application/json"); err == nil {
			t.Errorf("bypass accepted: %s", body)
		}
	}
	rule.Output.MinSeconds = 8
	rule.Output.RequireSeconds = true
	if validateVideoRequest(&rule, []byte(`{"prompt":"scene"}`), "application/json") == nil {
		t.Fatal("omitted duration bypassed tightened minimum")
	}
	rule = videoTestRule(t, "seedance-2.0-openai")
	rule.Output.GenerateAudio = false
	for _, body := range []string{`{}`, `{"parameters":{"audio":true}}`} {
		if validateVideoRequest(&rule, []byte(body), "application/json") == nil {
			t.Fatal("audio default or alias bypassed restriction", body)
		}
	}
	if err := validateVideoRequest(&rule, []byte(`{"generate_audio":false}`), "application/json"); err != nil {
		t.Fatal(err)
	}
}

func TestVideoCapabilityMultipartPromptAndGraphMetadata(t *testing.T) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	_ = writer.WriteField("prompt", "[wide shot] a scene")
	_ = writer.WriteField("seconds", "6")
	_ = writer.WriteField("metadata", `{"parameters":{"resolution":"720P"}}`)
	_ = writer.Close()
	rule := videoTestRule(t, "wan3.0-openai")
	input := CanvasMediaRequest{Body: body.Bytes(), ContentType: writer.FormDataContentType()}
	if err := validateVideoRequest(&rule, input.Body, input.ContentType); err != nil {
		t.Fatal(err)
	}
	converted, err := agentCanvasGraphRequest(input)
	if err != nil {
		t.Fatal(err)
	}
	if err := validateVideoRequest(&rule, converted.Body, converted.ContentType); err != nil {
		t.Fatal(err)
	}
}

func TestVideoCapabilitySnapshotKeepsRequiredParameters(t *testing.T) {
	rule, err := parseVideoCapability(`{"video":{"template":"wan3.0-openai","output":{"maxSeconds":8,"resolutions":["720p"],"ratios":["16:9"]}}}`)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(rule)
	decoded, err := decodeVideoCapabilitySnapshot(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{`{}`, `{"seconds":6}`, `{"seconds":6,"resolution":"720p"}`, `{"seconds":-1,"resolution":"720p","ratio":"16:9"}`} {
		if validateVideoRequest(decoded, []byte(body), "application/json") == nil {
			t.Fatal("missing parameter accepted", body)
		}
	}
	if err := validateVideoRequest(decoded, []byte(`{"seconds":6,"resolution":"720p","ratio":"16:9"}`), "application/json"); err != nil {
		t.Fatal(err)
	}
	channel := model.ModelChannel{Protocol: "gemini"}
	if _, err := resolveVideoRequestCapability(CanvasMediaRequest{Model: "wan3.0-video", Channel: channel, VideoCapabilityJSON: string(raw)}); err == nil {
		t.Fatal("changed protocol accepted snapshot")
	}
	for _, name := range []string{"seedance-20", "seedance-2.1", "seedance-2.50", "other-seedance-200"} {
		if videoTemplateForUpstream(name) != "" {
			t.Fatal("unknown model recognized", name)
		}
	}
}

func TestVideoCapabilityAudioAliasAndDimensionConflicts(t *testing.T) {
	rule := videoTestRule(t, "wan3.0-openai")
	for _, body := range []string{`{"audio":false}`, `{"audio":true}`, `{"audio_url":"a"}`} {
		if err := validateVideoRequest(&rule, []byte(body), "application/json"); err != nil {
			t.Fatal(body, err)
		}
	}
	for _, body := range []string{`{"size":"100000x720"}`, `{"size":"1280x720","ratio":"9:16"}`, `{"size":"720p","resolution":"1080p"}`} {
		if validateVideoRequest(&rule, []byte(body), "application/json") == nil {
			t.Fatal("conflict accepted", body)
		}
	}
}

func TestVideoCapabilityAgentAliasPreservesInputAndRoles(t *testing.T) {
	for _, name := range []string{"wan3.0-video", "seedance-2.0", "seedance-2.5"} {
		job := agentMediaJob{config: map[string]any{"model": "premium", "videoSeconds": 31,
			"size": "16:9", "vquality": "720p", "videoGenerateAudio": false},
			channel: model.ModelChannel{Models: []string{name}, ModelAliases: map[string]string{name: "premium"}}}
		payload, _, _, err := job.videoRequest(context.Background(), "scene", nil, nil)
		if err != nil || payload["model"] != "premium" || payload["seconds"] != 31 {
			t.Fatal(payload, err)
		}
		raw, _ := json.Marshal(payload)
		rule := videoTestRule(t, videoTemplateForUpstream(name))
		if validateVideoRequest(&rule, raw, "application/json") == nil {
			t.Fatal("agent clamped invalid seconds", name)
		}
		job.config["videoSeconds"] = 6
		refs := []agentMediaReference{{id: "image", kind: "image", value: "image-url"},
			{id: "video", kind: "video", value: "video-url"}}
		payload, _, _, err = job.videoRequest(context.Background(), "scene", nil, refs)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ = json.Marshal(payload)
		if err := validateVideoRequest(&rule, raw, "application/json"); err != nil {
			t.Fatal(name, err, string(raw))
		}
		if strings.Contains(name, "seedance") && payload["input_reference"] != nil {
			t.Fatal("ordinary image incorrectly became first frame in multimodal mode")
		}
	}
}

func TestVideoCapabilityImageSizeRejectsBeforeBilling(t *testing.T) {
	canvasAgentDiagnosticTestLogs(t)
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls++; w.WriteHeader(500) }))
	defer server.Close()
	rule := videoTestRule(t, "wan3.0-openai")
	limit := rule.Inputs["reference_image"]
	limit.MaxBytes = 1
	rule.Inputs["reference_image"] = limit
	raw, _ := json.Marshal(rule)
	image := "data:image/png;base64," + base64.StdEncoding.EncodeToString(videoTestPNG(t, 239, 240, false))
	body, _ := json.Marshal(map[string]any{"seconds": 6, "images": []string{image}})
	_, status, _, billing, err := ExecuteCanvasMediaRequest(context.Background(), CanvasMediaRequest{
		User: model.AuthUser{ID: "test-user"}, Model: "wan3.0-video", Endpoint: "/videos",
		Channel: model.ModelChannel{BaseURL: server.URL}, VideoCapabilityJSON: string(raw), Body: body,
		ContentType: "application/json"})
	if err == nil || !strings.Contains(err.Error(), "大小") || status != 400 || billing != nil || calls != 0 {
		t.Fatalf("status=%d bill=%v calls=%d err=%v", status, billing, calls, err)
	}
}

func TestVideoCapabilityAllChannelIdentity(t *testing.T) {
	rule := videoTestRule(t, "wan3.0-openai")
	channels := []model.ModelChannel{
		{Enabled: true, Models: []string{"wan3.0-video"}, ModelAliases: map[string]string{"wan3.0-video": "premium"}},
		{Enabled: true, Models: []string{"wan3.0-video-prime"}, ModelAliases: map[string]string{"wan3.0-video-prime": "premium"}},
	}
	if err := validateVideoCapabilityChannels(rule, "premium", channels); err != nil {
		t.Fatal(err)
	}
	channels[1].Models = []string{"seedance-2.0"}
	channels[1].ModelAliases = map[string]string{"seedance-2.0": "premium"}
	if validateVideoCapabilityChannels(rule, "premium", channels) == nil {
		t.Fatal("mixed templates accepted")
	}
	channels[1].Enabled = false
	if err := validateVideoCapabilityChannels(rule, "premium", channels); err != nil {
		t.Fatal(err)
	}
}

func TestVideoCapabilityCumulativeDurationAndResolvedFrames(t *testing.T) {
	for _, name := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(name); err != nil {
			t.Skip(name + " not installed")
		}
	}
	data, err := exec.Command("ffmpeg", "-nostdin", "-v", "error", "-f", "lavfi", "-i",
		"color=c=black:s=240x240:r=16", "-t", "8", "-an", "-c:v", "mpeg4",
		"-movflags", "frag_keyframe+empty_moov", "-f", "mp4", "pipe:1").Output()
	if err != nil {
		t.Fatal(err)
	}
	wan := videoTestRule(t, "wan3.0-openai")
	value := "data:video/mp4;base64," + base64.StdEncoding.EncodeToString(data)
	body, _ := json.Marshal(map[string]any{"seconds": 6, "reference_videos": []string{value, value}})
	err = validateVideoRequestMedia(context.Background(), &wan,
		CanvasMediaRequest{Body: body, ContentType: "application/json"})
	if err == nil || !strings.Contains(err.Error(), "累计时长") {
		t.Fatal("expected cumulative duration rejection, got", err)
	}
	seed := videoTestRule(t, "seedance-2.0-openai")
	value = "data:image/png;base64," + base64.StdEncoding.EncodeToString(videoTestPNG(t, 300, 300, false))
	for _, mixed := range []bool{false, true} {
		fields := map[string]any{"input_reference": value}
		if mixed {
			fields["images"] = []string{value}
		} else {
			fields["content"] = []any{map[string]any{"type": "image_url", "role": "last_frame",
				"image_url": map[string]any{"url": value}}}
		}
		body, _ = json.Marshal(fields)
		err = validateVideoRequestMedia(context.Background(), &seed,
			CanvasMediaRequest{Body: body, ContentType: "application/json"})
		if (err != nil) != mixed || mixed && !strings.Contains(err.Error(), "首尾帧") {
			t.Fatalf("resolved frame mixed=%v: %v", mixed, err)
		}
	}
	if validateVideoMediaFacts(wan.Inputs["reference_video"], videoMediaFacts{Seconds: math.NaN()}, 1) == nil {
		t.Fatal("nonfinite facts accepted")
	}
}

func TestVideoCapabilityAudioCumulativeDuration(t *testing.T) {
	for _, name := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(name); err != nil {
			t.Skip(name + " not installed")
		}
	}
	data, err := exec.Command("ffmpeg", "-nostdin", "-v", "error", "-f", "lavfi", "-i",
		"anullsrc=r=16000:cl=mono", "-t", "8", "-c:a", "pcm_s16le", "-f", "wav", "pipe:1").Output()
	if err != nil {
		t.Fatal(err)
	}
	rule := videoTestRule(t, "wan3.0-openai")
	value := "data:audio/wav;base64," + base64.StdEncoding.EncodeToString(data)
	for _, count := range []int{1, 2} {
		refs := []string{value}
		if count == 2 {
			refs = append(refs, value)
		}
		body, _ := json.Marshal(map[string]any{"seconds": 6, "reference_audios": refs})
		err := validateVideoRequestMedia(context.Background(), &rule,
			CanvasMediaRequest{Body: body, ContentType: "application/json"})
		if (err != nil) != (count == 2) || count == 2 && !strings.Contains(err.Error(), "累计时长") {
			t.Fatalf("audio references=%d: %v", count, err)
		}
	}
}

func TestVideoCapabilityValidationSlotCancellation(t *testing.T) {
	for range cap(videoMediaValidationSlots) {
		videoMediaValidationSlots <- struct{}{}
		defer func() { <-videoMediaValidationSlots }()
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	rule := videoTestRule(t, "wan3.0-openai")
	err := validateVideoRequestMedia(ctx, &rule,
		CanvasMediaRequest{Body: []byte(`{}`), ContentType: "application/json"})
	if err == nil || !strings.Contains(err.Error(), "已取消") {
		t.Fatal("cancelled slot wait was not rejected", err)
	}
}
