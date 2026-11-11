package service

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/CrowWizard/canvas/model"
)

const wangpaiTestDirectory = `{"models":[{"id":"video-1","inputs":[
    {"id":"prompt","type":"text","max":50},
    {"id":"quality","type":"enum","options":["720P"],"default":"720P","required":true},
    {"id":"duration","type":"enum","options":["5","15"],"default":"5","required":true},
    {"id":"aspect_ratio","type":"enum","options":["16:9"]},
    {"id":"image1","type":"imageUrl"},{"id":"image2","type":"imageUrl"},
    {"id":"clip1","type":"videoUrl"},{"id":"clip2","type":"videoUrl"},
    {"id":"sound1","type":"audioUrl"},{"id":"sound2","type":"audioUrl"},
    {"id":"generate_audio","type":"boolean","default":true}
]}]}`

func wangpaiTestSchema(t *testing.T) wangpaiModel {
	t.Helper()
	var payload struct {
		Models []wangpaiModel `json:"models"`
	}
	if err := json.Unmarshal([]byte(wangpaiTestDirectory), &payload); err != nil {
		t.Fatal(err)
	}
	return payload.Models[0]
}

func TestWangpaiMediaRequestWithMultipleReferences(t *testing.T) {
	canvasAgentDiagnosticTestLogs(t)
	video, err := exec.Command("ffmpeg", "-nostdin", "-v", "error", "-f", "lavfi", "-i",
		"color=c=black:s=320x320:r=24", "-t", "5", "-an", "-c:v", "mpeg4",
		"-movflags", "frag_keyframe+empty_moov", "-f", "mp4", "pipe:1").Output()
	if err != nil {
		t.Fatal(err)
	}
	audio, err := exec.Command("ffmpeg", "-nostdin", "-v", "error", "-f", "lavfi", "-i",
		"sine=frequency=440:sample_rate=8000", "-t", "5", "-f", "mp3", "pipe:1").Output()
	if err != nil {
		t.Fatal(err)
	}
	posts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/models":
			_, _ = w.Write([]byte(wangpaiTestDirectory))
		case "/v1.mp4", "/v2.mp4":
			_, _ = w.Write(video)
		case "/a1.mp3", "/a2.mp3":
			_, _ = w.Write(audio)
		case "/api/v1/generations":
			posts++
			var got struct {
				Inputs map[string]any `json:"inputs"`
			}
			_ = json.NewDecoder(r.Body).Decode(&got)
			for key, suffix := range map[string]string{"clip1": "/v1.mp4", "clip2": "/v2.mp4", "sound1": "/a1.mp3", "sound2": "/a2.mp3"} {
				if !strings.HasSuffix(fmt.Sprint(got.Inputs[key]), suffix) {
					t.Errorf("missing reference %s", key)
				}
			}
			_, _ = w.Write([]byte(`{"generation":{"id":"multi-ref","status":"processing"}}`))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer server.Close()
	previous := safeProxyHTTPClient
	safeProxyHTTPClient = server.Client()
	defer func() { safeProxyHTTPClient = previous }()
	media := []any{}
	for _, suffix := range []string{"/v1.mp4", "/v2.mp4", "/a1.mp3", "/a2.mp3"} {
		kind := "reference_video"
		if strings.HasSuffix(suffix, "mp3") {
			kind = "reference_audio"
		}
		media = append(media, map[string]any{"type": kind, "url": server.URL + suffix})
	}
	fields := map[string]any{"model": "video-1", "seconds": 15, "resolution": "720p", "generate_audio": false,
		"metadata": map[string]any{"input": map[string]any{"media": media}}}
	body, _ := json.Marshal(fields)
	input := CanvasMediaRequest{User: model.AuthUser{ID: "test-user"}, BYOK: true, Model: "video-1", Endpoint: "/videos",
		Channel: model.ModelChannel{ID: "agent-byok:multi", Protocol: "wangpai", BaseURL: server.URL}, Body: body, ContentType: "application/json"}
	_, status, _, _, err := ExecuteCanvasMediaRequest(context.Background(), input)
	if err != nil || status != 200 || posts != 1 {
		t.Fatalf("status=%d posts=%d err=%v", status, posts, err)
	}
	// 第三个视频超过目录槽位，即使带不可用内联素材也应先按数量拒绝。
	media = append(media, map[string]any{"type": "reference_video", "url": "data:video/mp4;base64," + base64.StdEncoding.EncodeToString([]byte("bad"))})
	fields["metadata"].(map[string]any)["input"] = map[string]any{"media": media}
	input.Body, _ = json.Marshal(fields)
	_, status, _, _, err = ExecuteCanvasMediaRequest(context.Background(), input)
	if err == nil || status != 400 || posts != 1 || !strings.Contains(err.Error(), "数量") {
		t.Fatalf("overflow not rejected first: %v", err)
	}
}

func TestWangpaiDirectoryCache(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = w.Write([]byte(wangpaiTestDirectory))
	}))
	defer server.Close()
	channel := model.ModelChannel{Protocol: "wangpai", BaseURL: server.URL, APIKey: "test-key"}
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := loadWangpaiDirectory(context.Background(), channel, false); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatalf("cache misses: %d", calls.Load())
	}
	if _, err := fetchWangpaiAdminChannelModels(channel); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 {
		t.Fatal("manual refresh did not fetch")
	}
	entry := wangpaiDirectorySlot(channel)
	entry.Lock()
	entry.expires = time.Now().Add(-time.Second)
	entry.Unlock()
	if _, err := loadWangpaiDirectory(context.Background(), channel, false); err != nil {
		t.Fatal(err)
	}
	channel.APIKey = "another-key"
	if _, err := loadWangpaiDirectory(context.Background(), channel, false); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 4 {
		t.Fatalf("expiry/key isolation calls=%d", calls.Load())
	}
}

func TestWangpaiRequestSchemaMapping(t *testing.T) {
	fields := map[string]any{}
	body := `{"model":"video-1","prompt":"@1 镜头","seconds":"15","generate_audio":false,
        "metadata":{"parameters":{"resolution":"720p","ratio":"16:9"},"input":{"media":[
        {"type":"reference_image","url":"https://example.com/i1.png"},
        {"type":"reference_image","url":"https://example.com/i2.png"},
        {"type":"reference_video","url":"https://example.com/v1.mp4"},
        {"type":"reference_video","url":"https://example.com/v2.mp4"},
        {"type":"reference_audio","url":"https://example.com/a1.mp3"},
        {"type":"reference_audio","url":"https://example.com/a2.mp3"}]}}}`
	if err := json.Unmarshal([]byte(body), &fields); err != nil {
		t.Fatal(err)
	}
	got, err := wangpaiRequestInputs(context.Background(), fields, wangpaiTestSchema(t))
	if err != nil {
		t.Fatal(err)
	}
	expected := map[string]any{"prompt": "@1 镜头", "duration": "15", "quality": "720P", "aspect_ratio": "16:9",
		"generate_audio": false, "image1": "https://example.com/i1.png", "image2": "https://example.com/i2.png",
		"clip1": "https://example.com/v1.mp4", "clip2": "https://example.com/v2.mp4",
		"sound1": "https://example.com/a1.mp3", "sound2": "https://example.com/a2.mp3"}
	if !reflect.DeepEqual(got, expected) {
		t.Fatalf("got=%v want=%v", got, expected)
	}
	fields["seconds"] = "10"
	if _, err = wangpaiRequestInputs(context.Background(), fields, wangpaiTestSchema(t)); err == nil {
		t.Fatal("unsupported duration accepted")
	}
	delete(fields, "seconds")
	if _, err = wangpaiRequestInputs(context.Background(), fields, wangpaiTestSchema(t)); err == nil {
		t.Fatal("missing duration silently defaulted")
	}
}

func TestWangpaiRejectsInvalidFields(t *testing.T) {
	schema := wangpaiTestSchema(t)
	for _, body := range []string{
		`{"seconds":5,"videos":["data:video/mp4;base64,YQ==","https://example.com/2.mp4","https://example.com/3.mp4"]}`,
		`{"seconds":5,"audios":["https://example.com/1.mp3","https://example.com/2.mp3","https://example.com/3.mp3"]}`,
		`{"seconds":5,"first_frame_url":"https://example.com/i.png"}`,
		`{"seconds":5,"prompt":"` + strings.Repeat("😀", 26) + `"}`,
	} {
		fields := map[string]any{}
		_ = json.Unmarshal([]byte(body), &fields)
		if _, err := wangpaiRequestInputs(context.Background(), fields, schema); err == nil {
			t.Fatalf("accepted: %s", body)
		}
	}
	schema.Inputs = append(schema.Inputs, wangpaiModelInput{ID: "unknown_required", Type: "number", Required: true})
	if _, err := wangpaiRequestInputs(context.Background(), map[string]any{"seconds": 5}, schema); err == nil {
		t.Fatal("missing required input accepted")
	}
}

func TestWangpaiReferenceDefaultsNeverAddUnvalidatedMedia(t *testing.T) {
	schema := wangpaiTestSchema(t)
	schema.Inputs[4].Default = "http://127.0.0.1/private.png"
	fields := map[string]any{"seconds": 5, "resolution": "720p"}
	got, err := wangpaiRequestInputs(context.Background(), fields, schema)
	if err != nil {
		t.Fatal(err)
	}
	if _, exists := got["image1"]; exists {
		t.Fatal("directory default bypassed media validation")
	}
	schema.Inputs[4].Required = true
	if _, err = wangpaiRequestInputs(context.Background(), fields, schema); err == nil {
		t.Fatal("required reference substituted with directory default")
	}
}

func TestWangpaiDirectoryFailureAndRedirectSafety(t *testing.T) {
	var calls, redirected int
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { redirected++ }))
	defer target.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		http.Redirect(w, r, target.URL, http.StatusFound)
	}))
	defer server.Close()
	channel := model.ModelChannel{Protocol: "wangpai", BaseURL: server.URL, APIKey: "private-test"}
	for i := 0; i < 2; i++ {
		_, err := loadWangpaiDirectory(context.Background(), channel, false)
		if err == nil || strings.Contains(err.Error(), "private-test") {
			t.Fatalf("unsafe error: %v", err)
		}
	}
	if calls != 1 || redirected != 0 {
		t.Fatalf("calls=%d redirects=%d", calls, redirected)
	}
	if _, err := fetchWangpaiAdminChannelModels(channel); err == nil || calls != 2 {
		t.Fatal("manual refresh did not retry failed directory")
	}
	channel.ID = "agent-byok:untrusted"
	channel.APIKey = "different-test"
	if _, err := loadWangpaiDirectory(context.Background(), channel, false); err == nil || calls != 2 {
		t.Fatal("BYOK directory bypassed SSRF protection")
	}
}

func TestWangpaiMediaRequestUsesDirectory(t *testing.T) {
	canvasAgentDiagnosticTestLogs(t)
	var gets, posts int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/v1/models" {
			gets++
			_, _ = w.Write([]byte(wangpaiTestDirectory))
			return
		}
		posts++
		if r.URL.Path != "/api/v1/generations" || r.Header.Get("Idempotency-Key") != "test-intent" {
			t.Errorf("invalid generation path/header")
		}
		var got map[string]any
		_ = json.NewDecoder(r.Body).Decode(&got)
		want := map[string]any{"modelId": "video-1", "inputs": map[string]any{"prompt": "镜头", "duration": "15",
			"quality": "720P", "aspect_ratio": "16:9", "generate_audio": false}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got=%v want=%v", got, want)
		}
		_, _ = w.Write([]byte(`{"generation":{"id":"generation-1","status":"processing"}}`))
	}))
	defer server.Close()
	previous := safeProxyHTTPClient
	safeProxyHTTPClient = server.Client()
	defer func() { safeProxyHTTPClient = previous }()
	channel := model.ModelChannel{ID: "agent-byok:test", Protocol: "wangpai", BaseURL: server.URL + "/api/v1",
		Models: []string{"video-1"}, ModelAliases: map[string]string{"video-1": "premium"}}
	input := CanvasMediaRequest{User: model.AuthUser{ID: "test-user"}, BYOK: true, Channel: channel, Model: "premium",
		Endpoint: "/videos", GenerationID: "test-intent", ContentType: "application/json",
		Body: []byte(`{"model":"premium","prompt":"镜头","seconds":"15","generate_audio":false,
            "metadata":{"parameters":{"resolution":"720p","ratio":"16:9"}}}`)}
	_, status, _, _, err := ExecuteCanvasMediaRequest(context.Background(), input)
	if err != nil || status != 200 || gets != 1 || posts != 1 {
		t.Fatalf("status=%d gets=%d posts=%d err=%v", status, gets, posts, err)
	}
	input.Body = []byte(`{"model":"premium","seconds":"10","generate_audio":false}`)
	_, status, _, _, err = ExecuteCanvasMediaRequest(context.Background(), input)
	if err == nil || status != 400 || gets != 1 || posts != 1 {
		t.Fatalf("invalid duration reached provider: %v", err)
	}
}
