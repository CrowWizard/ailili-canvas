package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"reflect"
	"testing"

	"github.com/CrowWizard/canvas/model"
)

func TestSeedanceMetadataMediaRequest(t *testing.T) {
	canvasAgentDiagnosticTestLogs(t)
	want := `{"model":"doubao-seedance-2-5-260628","prompt":"电影镜头","seconds":5,"metadata":{
		"resolution":"720p","ratio":"adaptive","generate_audio":true,"watermark":false,
		"omni_reference_task_type":"reference"}}`
	for _, body := range []string{
		`{"model":"seedance-2.5","content":[{"type":"text","text":"电影镜头"}],"duration":5,
		"resolution":"720p","ratio":"adaptive","generate_audio":true,"watermark":false,
		"omni_reference_task_type":"reference"}`,
		`{"model":"seedance-2.5","prompt":"电影镜头","seconds":5,"metadata":{
		"resolution":"720p","ratio":"adaptive","generate_audio":true,"watermark":false,
		"omni_reference_task_type":"reference"}}`,
	} {
		requests := 0
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests++
			if r.URL.Path != "/v1/videos" || r.Header.Get("Content-Type") != "application/json" {
				t.Errorf("path=%s type=%s", r.URL.Path, r.Header.Get("Content-Type"))
			}
			var got, expected map[string]any
			if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
				t.Error(err)
			}
			if err := json.Unmarshal([]byte(want), &expected); err != nil {
				t.Error(err)
			}
			if !reflect.DeepEqual(got, expected) {
				t.Errorf("body=%v want=%v", got, expected)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"id":"test-video","status":"queued"}`)
		}))
		previous := safeProxyHTTPClient
		safeProxyHTTPClient = server.Client()
		_, status, _, _, err := ExecuteCanvasMediaRequest(context.Background(), CanvasMediaRequest{
			User: model.AuthUser{ID: "test-user"}, BYOK: true, Model: "seedance-2.5",
			Channel: model.ModelChannel{ID: "agent-byok:test", Protocol: ModelChannelProtocolOpenAISeedance,
				BaseURL: server.URL + "/v1", Models: []string{"doubao-seedance-2-5-260628"},
				ModelAliases: map[string]string{"doubao-seedance-2-5-260628": "seedance-2.5"}},
			Endpoint: "/videos", Body: []byte(body), ContentType: "application/json",
		})
		safeProxyHTTPClient = previous
		server.Close()
		if err != nil || status != http.StatusOK || requests != 1 {
			t.Fatalf("err=%v status=%d requests=%d", err, status, requests)
		}
	}
}

func TestSeedanceMetadataPaths(t *testing.T) {
	for _, protocol := range []string{ModelChannelProtocolOpenAISeedance, ModelChannelProtocolOpenAISeedanceTun} {
		channel := model.ModelChannel{Protocol: protocol, BaseURL: "https://example.test/v1"}
		for _, path := range []string{"/videos", "/videos/task-1", "/videos/task-1/content"} {
			got := MediaResolveAIProxyPath(channel, "doubao-seedance-2-5-260628", path)
			if got != "/v1"+path {
				t.Errorf("protocol=%s path=%s got=%s", protocol, path, got)
			}
			if got := BuildModelChannelURL(channel, got); got != "https://example.test/v1"+path {
				t.Errorf("URL=%s", got)
			}
		}
		for _, content := range []bool{false, true} {
			want := "https://example.test/v1/videos/task-1"
			if content {
				want += "/content"
			}
			got, err := canvasGraphVideoProviderURL(channel, "seedance-2.5", "task-1", content)
			if err != nil || got != want {
				t.Errorf("graph URL=%s err=%v", got, err)
			}
		}
	}
	if got := MediaResolveAIProxyPath(model.ModelChannel{Protocol: "openai"}, "seedance-2.5", "/videos"); got != "/videos" {
		t.Errorf("unrelated protocol path=%s", got)
	}
}

func TestSeedanceMetadataBilling(t *testing.T) {
	price := videoPriceWithRules(
		model.VideoPriceRule{Size: "720p", Audio: "on", RefVideo: "on", Credits: 9},
		model.VideoPriceRule{Size: "720p", Audio: "off", RefVideo: "on", Credits: 4},
	)
	for _, tc := range []struct {
		audio string
		want  int
	}{{"true", 45}, {"false", 20}} {
		body := `{"seconds":5,"metadata":{"resolution":"720p","generate_audio":` + tc.audio + `,
		"content":[{"type":"video_url","role":"reference_video","video_url":{"url":"https://example.test/v.mp4"}}]}}`
		q, reserved, err := QuoteModelBilling(price, []byte(body), "application/json")
		if err != nil || reserved != tc.want || q.Size != "720p" || q.RefVideo != "on" {
			t.Fatalf("quote=%+v reserved=%d err=%v want=%d", q, reserved, err, tc.want)
		}
		actual, err := CalculateModelBilling(price, q, model.BillingUsage{Reported: true, DurationMillis: 5000})
		if err != nil || actual != reserved {
			t.Fatalf("settlement=%d err=%v reserved=%d", actual, err, reserved)
		}
	}
}

func TestSeedanceMetadataReferenceContract(t *testing.T) {
	refs := []any{}
	for _, tc := range []struct{ kind, role, file string }{
		{"image_url", "reference_image", "reference.jpg"},
		{"video_url", "reference_video", "reference.mp4"},
		{"audio_url", "reference_audio", "reference.mp3"},
	} {
		refs = append(refs, map[string]any{"type": tc.kind, "role": tc.role,
			tc.kind: map[string]any{"url": "https://example.test/" + tc.file}})
	}
	for _, upstream := range []string{"doubao-seedance-2-0-260128", "doubao-seedance-2-5-260628"} {
		want := map[string]any{"model": upstream, "prompt": "电影镜头", "seconds": float64(5),
			"metadata": map[string]any{"resolution": "720p", "ratio": "adaptive", "generate_audio": true,
				"watermark": false, "omni_reference_task_type": "reference", "content": refs}}
		canonical, err := json.Marshal(want)
		if err != nil {
			t.Fatal(err)
		}
		ark := map[string]any{"model": upstream, "duration": 5, "resolution": "720p", "ratio": "adaptive",
			"generate_audio": true, "watermark": false, "omni_reference_task_type": "reference",
			"content": append([]any{map[string]any{"type": "text", "text": "电影镜头"}}, refs...)}
		legacy, err := json.Marshal(ark)
		if err != nil {
			t.Fatal(err)
		}
		for _, body := range [][]byte{canonical, legacy} {
			out, kind, err := SeedanceVideoBody(body, "application/json; charset=utf-8")
			if err != nil || kind != "application/json" {
				t.Fatalf("type=%s err=%v", kind, err)
			}
			var got map[string]any
			if err := json.Unmarshal(out, &got); err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("body=%s err=%v want=%v", out, err, want)
			}
			rule, err := resolveVideoRequestCapability(CanvasMediaRequest{BYOK: true, Model: upstream,
				Channel: model.ModelChannel{Protocol: ModelChannelProtocolOpenAISeedance}})
			if err != nil {
				t.Fatal(err)
			}
			spec, err := inspectVideoRequest(rule, out, kind)
			if err != nil || len(spec.References) != 3 || spec.Seconds != 5 {
				t.Fatalf("spec=%+v err=%v", spec, err)
			}
		}
	}
}

func TestSeedanceMetadataPromptAndFiltering(t *testing.T) {
	for _, tc := range []struct{ body, prompt string }{
		{`{"model":"m","prompt":"明确提示词","seconds":5,"duration":6,"resolution_name":"720p",
		"aspect_ratio":"16:9","content":[{"type":"text","text":"忽略的文字"}],"api_key":"private",
		"metadata":{"watermark":false,"generate_audio":false,"api_key":"private","internal":true}}`, "明确提示词"},
		{`{"model":"m","duration":5,"size":"720p","aspect_ratio":"16:9","content":[
		{"type":"text","text":"第一段"},{"type":"text","text":"第二段"}],
		"metadata":{"watermark":false,"generate_audio":false}}`, "第一段\n第二段"},
	} {
		out, _, err := SeedanceVideoBody([]byte(tc.body), "application/json")
		if err != nil {
			t.Fatal(err)
		}
		want := map[string]any{"model": "m", "prompt": tc.prompt, "seconds": float64(5),
			"metadata": map[string]any{"resolution": "720p", "ratio": "16:9",
				"watermark": false, "generate_audio": false}}
		var got map[string]any
		if err := json.Unmarshal(out, &got); err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("body=%s err=%v want=%v", out, err, want)
		}
	}
}

func TestSeedanceMetadataRejectsInvalidInput(t *testing.T) {
	for _, body := range []string{
		`not json`, `null`, `[]`, `{}`, `{"prompt":"test"}`, `{"model":"m","prompt":"   "}`,
		`{"model":"m","prompt":"test","metadata":null}`,
		`{"model":"m","prompt":"test","metadata":[]}`,
		`{"model":"m","prompt":"test","content":{}}`,
		`{"model":"m","prompt":"test","metadata":{"content":[null]}}`,
		`{"model":"m","content":[{"type":"text","text":""}]}`,
		`{"model":"m","prompt":"test","content":[{"type":"unknown"}]}`,
		`{"model":"m","prompt":"test","content":[{"type":"image_url","role":"reference_image"}]}`,
		`{"model":"m","prompt":"test","content":[{"type":"audio_url","role":"reference_video",
		"audio_url":{"url":"https://example.test/a.mp3"}}]}`,
	} {
		if out, _, err := SeedanceVideoBody([]byte(body), "application/json"); err == nil {
			t.Errorf("invalid input accepted: %s -> %s", body, out)
		}
	}
	if _, _, err := SeedanceVideoBody([]byte(`{"prompt":"test"}`), "text/plain"); err == nil {
		t.Fatal("non-JSON content type accepted")
	}
}

func TestSeedanceMetadataCapabilityIsolation(t *testing.T) {
	for _, version := range []string{"2.0", "2.0-fast", "2.0-mini", "2.5"} {
		template := "seedance-" + version + "-metadata"
		rule, err := parseVideoCapability(`{"video":{"template":"` + template + `"}}`)
		if err != nil || rule == nil || rule.Inputs["reference_audio"].MaxCount == 0 {
			t.Fatalf("template=%s rule=%+v err=%v", template, rule, err)
		}
		raw, err := json.Marshal(rule)
		if err != nil {
			t.Fatal(err)
		}
		snapshot, err := decodeVideoCapabilitySnapshot(string(raw))
		if err != nil || !reflect.DeepEqual(snapshot, rule) {
			t.Fatalf("snapshot=%+v err=%v", snapshot, err)
		}
		name := "seedance-" + version
		metadata := model.ModelChannel{Protocol: ModelChannelProtocolOpenAISeedance}
		if err := checkVideoCapabilityChannel(rule, metadata, name); err != nil {
			t.Fatal(err)
		}
		flat := model.ModelChannel{Protocol: ModelChannelProtocolOpenAISeedanceTun}
		if checkVideoCapabilityChannel(rule, flat, name) == nil {
			t.Fatal("metadata audio capability leaked into flat protocol")
		}
		old, err := resolveVideoRequestCapability(CanvasMediaRequest{BYOK: true, Model: name, Channel: flat})
		if err != nil || old.Inputs["reference_audio"].MaxCount != 0 {
			t.Fatalf("flat capability changed: %+v %v", old, err)
		}
		if checkVideoCapabilityChannel(old, metadata, name) != nil {
			t.Fatal("existing restrictive model configuration rejected")
		}
	}
}

func TestSeedanceMetadataMediaRequestWithReferences(t *testing.T) {
	canvasAgentDiagnosticTestLogs(t)
	video, err := exec.Command("ffmpeg", "-nostdin", "-v", "error", "-f", "lavfi", "-i",
		"color=c=black:s=320x240:r=24", "-t", "5", "-an", "-c:v", "mpeg4",
		"-movflags", "frag_keyframe+empty_moov", "-f", "mp4", "pipe:1").Output()
	if err != nil {
		t.Fatal(err)
	}
	audio, err := exec.Command("ffmpeg", "-nostdin", "-v", "error", "-f", "lavfi", "-i",
		"sine=frequency=440:sample_rate=8000", "-t", "5", "-f", "mp3", "pipe:1").Output()
	if err != nil {
		t.Fatal(err)
	}
	refs := []any{}
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 320, 320))); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		kind, role, mime string
		data             []byte
	}{
		{"image_url", "reference_image", "image/png", picture.Bytes()},
		{"video_url", "reference_video", "video/mp4", video},
		{"audio_url", "reference_audio", "audio/mpeg", audio},
	} {
		refs = append(refs, map[string]any{"type": tc.kind, "role": tc.role, tc.kind: map[string]any{
			"url": "data:" + tc.mime + ";base64," + base64.StdEncoding.EncodeToString(tc.data)}})
	}
	want := map[string]any{"model": "doubao-seedance-2-5-260628", "prompt": "电影镜头", "seconds": float64(5),
		"metadata": map[string]any{"resolution": "720p", "ratio": "adaptive", "generate_audio": true,
			"watermark": false, "omni_reference_task_type": "reference", "content": refs}}
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		var got map[string]any
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Error(err)
		}
		if r.URL.Path != "/v1/videos" || !reflect.DeepEqual(got, want) {
			t.Error("reference request did not match metadata contract")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"reference-video","status":"queued"}`)
	}))
	defer server.Close()
	previous := safeProxyHTTPClient
	safeProxyHTTPClient = server.Client()
	defer func() { safeProxyHTTPClient = previous }()
	ark := map[string]any{"model": want["model"], "duration": 5, "resolution": "720p", "ratio": "adaptive",
		"generate_audio": true, "watermark": false, "omni_reference_task_type": "reference",
		"content": append([]any{map[string]any{"type": "text", "text": "电影镜头"}}, refs...)}
	for _, fields := range []map[string]any{want, ark} {
		body, err := json.Marshal(fields)
		if err != nil {
			t.Fatal(err)
		}
		before := requests
		_, status, _, _, err := ExecuteCanvasMediaRequest(context.Background(), CanvasMediaRequest{
			User: model.AuthUser{ID: "test-user"}, BYOK: true, Model: "doubao-seedance-2-5-260628",
			Channel: model.ModelChannel{ID: "agent-byok:test", Protocol: ModelChannelProtocolOpenAISeedance,
				BaseURL: server.URL}, Endpoint: "/videos", Body: body, ContentType: "application/json",
		})
		if err != nil || status != http.StatusOK || requests != before+1 {
			t.Fatalf("err=%v status=%d requests=%d", err, status, requests)
		}
	}
}
