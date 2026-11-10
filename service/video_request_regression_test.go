package service

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/CrowWizard/canvas/model"
)

func TestBillingVideoExplicitResolution(t *testing.T) {
	price := videoPriceWithRules(model.VideoPriceRule{Size: "480p", Audio: "any", Credits: 7})
	for _, field := range []string{"resolution_name", "resolution"} {
		for _, multipartBody := range []bool{false, true} {
			fields := map[string]string{"model": "doubao-2.0", "size": "864x496", field: "480p", "seconds": "6"}
			body, err := json.Marshal(fields)
			if err != nil {
				t.Fatal(err)
			}
			contentType := "application/json"
			if multipartBody {
				var buffer bytes.Buffer
				form := multipart.NewWriter(&buffer)
				for key, value := range fields {
					if err := form.WriteField(key, value); err != nil {
						t.Fatal(err)
					}
				}
				part, err := form.CreateFormFile("input_reference[]", "reference.png")
				if err != nil {
					t.Fatal(err)
				}
				if _, err := part.Write([]byte("reference-image-bytes")); err != nil {
					t.Fatal(err)
				}
				if err := form.Close(); err != nil {
					t.Fatal(err)
				}
				body, contentType = buffer.Bytes(), form.FormDataContentType()
			}
			quote, reserved, err := QuoteModelBilling(price, body, contentType)
			if err != nil || quote.Size != "480p" || reserved != 42 {
				t.Errorf("field=%s multipart=%v quote=%+v reserved=%d err=%v", field, multipartBody, quote, reserved, err)
				continue
			}
			actual, err := CalculateModelBilling(price, quote, model.BillingUsage{Reported: true, DurationMillis: 6000})
			if err != nil || actual != reserved {
				t.Errorf("settlement=%d reserved=%d err=%v", actual, reserved, err)
			}
		}
	}
	if _, _, err := QuoteModelBilling(price, []byte(`{"size":"864x496","resolution_name":"1080p","seconds":6}`), "application/json"); err == nil {
		t.Fatal("unconfigured explicit resolution accepted")
	}
}

func TestSeedanceTunMediaRequestSendsFlatBody(t *testing.T) {
	canvasAgentDiagnosticTestLogs(t)
	for _, body := range []string{
		`{"model":"seedance-2.0","content":[{"type":"text","text":"test"}],"images":[],"duration":6,"resolution":"480p","ratio":"16:9","generate_audio":false}`,
		`{"model":"seedance-2.0","prompt":"test","images":[],"seconds":6,"resolution":"480p","ratio":"16:9","generate_audio":false}`,
		`{"model":"seedance-2.5","content":[{"type":"text","text":"test"}],"images":[],"videos":[],"duration":6,"resolution":"720p","ratio":"16:9","generate_audio":false}`,
		`{"model":"seedance-2.5","prompt":"test","images":[],"videos":[],"seconds":6,"resolution":"720p","aspect_ratio":"16:9","generate_audio":false}`,
	} {
		modelName, upstream, resolution := "seedance-2.0", "doubao-seedance-2-0-260128", "480p"
		if strings.Contains(body, "seedance-2.5") {
			modelName, upstream, resolution = "seedance-2.5", "doubao-seedance-2-5-260628", "720p"
		}
		canvasAgentDiagnosticTestLogSink = nil
		requests := 0
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests++
			if r.URL.Path != "/v1/videos" || r.Header.Get("Content-Type") != "application/json" {
				t.Errorf("path=%s type=%s", r.URL.Path, r.Header.Get("Content-Type"))
			}
			var fields map[string]any
			if err := json.NewDecoder(r.Body).Decode(&fields); err != nil {
				t.Error(err)
			}
			want := map[string]any{"model": upstream, "seconds": float64(6),
				"prompt": "test", "resolution": resolution, "aspect_ratio": "16:9",
				"images": []any{}}
			if modelName == "seedance-2.5" {
				want["videos"] = []any{}
			}
			if !reflect.DeepEqual(fields, want) {
				t.Errorf("unexpected upstream fields: %v", fields)
			}
			for _, key := range []string{"content", "ratio", "duration", "generate_audio", "size", "input_reference", "input_video", "metadata"} {
				if _, exists := fields[key]; exists {
					t.Errorf("upstream retained %s", key)
				}
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"id":"test-video","status":"queued"}`)
		}))
		previous := safeProxyHTTPClient
		safeProxyHTTPClient = server.Client()
		_, status, _, _, err := ExecuteCanvasMediaRequest(context.Background(), CanvasMediaRequest{
			User: model.AuthUser{ID: "test-user"}, BYOK: true, Model: modelName,
			Channel: model.ModelChannel{ID: "agent-byok:test", Protocol: ModelChannelProtocolOpenAISeedanceTun,
				BaseURL: server.URL, Models: []string{upstream},
				ModelAliases: map[string]string{upstream: modelName}},
			Endpoint: "/videos", Body: []byte(body), ContentType: "application/json",
		})
		safeProxyHTTPClient = previous
		server.Close()
		if err != nil || status != http.StatusOK || requests != 1 {
			t.Fatalf("err=%v status=%d requests=%d", err, status, requests)
		}
		if len(canvasAgentDiagnosticTestLogSink) != 1 ||
			!strings.Contains(canvasAgentDiagnosticTestLogSink[0].RequestBody, `"requestStage":"upstream"`) {
			t.Fatal("missing sent-request log")
		}
	}
}

func TestSeedanceTunFlatBodyOnlyAllowedFields(t *testing.T) {
	body := `{"model":"m","prompt":"hi","size":"480p","ratio":"16:9","seconds":6,"generate_audio":false,"images":["a"],"omni_reference_task_type":"reference","return_last_frame":true}`
	out, _, err := SeedanceTunVideoBody([]byte(body), "application/json")
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(out, &fields); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"size", "omni_reference_task_type", "return_last_frame", "ratio", "generate_audio"} {
		if _, exists := fields[key]; exists {
			t.Errorf("flat request retained %s", key)
		}
	}
	if fields["aspect_ratio"] != "16:9" ||
		fields["seconds"] != float64(6) || fields["prompt"] != "hi" {
		t.Fatalf("flat fields lost: %s", out)
	}
}

func TestAIMediaLogRedactsArrayValues(t *testing.T) {
	media := "data:image/png;base64," + strings.Repeat("A", 600000)
	body, err := json.Marshal(map[string]any{
		"images": []any{media, map[string]any{"url": media}},
		"videos": []string{"data:video/mp4;base64,cHJpdmF0ZQ=="},
		"audios": []string{"data:audio/wav;base64,cHJpdmF0ZQ=="},
		"model": "doubao-seedance-2-0-260128", "seconds": 6,
	})
	if err != nil {
		t.Fatal(err)
	}
	summary := SummarizeAIMediaRequest(body, "application/json")
	if strings.Contains(summary, "base64,") || len(summary) > 2000 || !json.Valid([]byte(summary)) {
		t.Fatal("array media leaked or obscured request diagnostics")
	}
	if !strings.Contains(summary, "doubao-seedance-2-0-260128") || !strings.Contains(summary, `"seconds": 6`) {
		t.Fatal("request metadata lost")
	}
}
