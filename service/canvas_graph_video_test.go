package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
)

func graphVideoTestFile(t *testing.T) []byte {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg unavailable")
	}
	path := filepath.Join(t.TempDir(), "video.mp4")
	output, err := exec.Command("ffmpeg", "-nostdin", "-v", "error", "-f", "lavfi", "-i",
		"color=c=blue:s=32x24:r=10:d=1", "-c:v", "mpeg4", "-t", "1", path).CombinedOutput()
	if err != nil {
		t.Fatalf("fixture: %v %s", err, output)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestCanvasGraphVideoProbeRejectsExternalFilePlaylists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "source.mp4")
	if err := os.WriteFile(path, graphVideoTestFile(t), 0600); err != nil {
		t.Fatal(err)
	}
	playlist := []byte("#EXTM3U\n#EXT-X-TARGETDURATION:1\n#EXT-X-MEDIA-SEQUENCE:0\n#EXTINF:1,\n" + path + "\n#EXT-X-ENDLIST\n")
	if _, _, _, err := probeAgentMedia(context.Background(), playlist, true); err == nil {
		t.Fatal("untrusted media opened a second local file")
	}
}

func TestCanvasGraphVideoProbeRestrictsProtocolsAndDemuxers(t *testing.T) {
	dir := t.TempDir()
	script := "#!/bin/sh\ncase \" $* \" in *' -protocol_whitelist file,pipe '*) ;; *) exit 1;; esac\n" +
		"case \" $* \" in *' -format_whitelist mov,matroska,webm,avi,mpegts,mpeg,ogg '*) ;; *) exit 1;; esac\n" +
		"printf '%s' '{\"streams\":[{\"codec_type\":\"video\",\"width\":32,\"height\":24,\"duration\":\"1\"}]}'\n"
	if err := os.WriteFile(filepath.Join(dir, "ffprobe"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	if _, _, _, err := probeAgentMedia(context.Background(), []byte("fixture"), true); err != nil {
		t.Fatal("probe may open untrusted external media", err)
	}
}

func TestCanvasGraphVideoPersistsActualMediaOnly(t *testing.T) {
	data := graphVideoTestFile(t)
	calls := 0
	upload := func(_ context.Context, filename, contentType string, payload []byte) (UploadedStorageObject, error) {
		calls++
		if filename != "canvas-video.mp4" || contentType != "video/mp4" || len(payload) != len(data) {
			t.Fatal(filename, contentType)
		}
		return UploadedStorageObject{StorageKey: "server:video"}, nil
	}
	outputs, err := persistCanvasGraphVideo(context.Background(), data, upload)
	if err != nil || len(outputs) != 1 || calls != 1 {
		t.Fatal(outputs, err)
	}
	output := outputs[0]
	if output.StorageObjectID != "video" || output.Width != 32 || output.Height != 24 ||
		output.DurationMs < 900 || output.DurationMs > 1100 || output.Bytes != int64(len(data)) {
		t.Fatal(output)
	}
	for _, invalid := range [][]byte{nil, []byte("not video"), make([]byte, storageVideoMaxBytes+1),
		[]byte("#EXTM3U\nhttps://example.test/private.mp4")} {
		if _, err := persistCanvasGraphVideo(context.Background(), invalid, upload); err == nil {
			t.Fatal("invalid video uploaded")
		}
	}
	if calls != 1 {
		t.Fatal(calls)
	}
}

func TestCanvasGraphVideoPollsWithoutResubmittingAndSavesBeforeBilling(t *testing.T) {
	posts, polls, saved, finalized, stored := 0, 0, false, false, false
	request := CanvasMediaRequest{Model: "video", GenerationID: "attempt",
		BillingReady: func(string) error { return nil }}
	ops := canvasGraphVideoOps{
		execute: func(_ context.Context, request CanvasMediaRequest) ([]byte, int, string, *ModelBilling, error) {
			posts++
			if !request.DeferVideoBilling {
				t.Fatal("video billed before provider fact is saved")
			}
			if err := request.BillingReady(""); err != nil {
				t.Fatal(err)
			}
			return []byte(`{"id":"provider","status":"queued"}`), 200, "application/json", nil, nil
		},
		poll: func(_ context.Context, id string) ([]byte, error) {
			polls++
			if id != "provider" {
				t.Fatal(id)
			}
			if polls == 1 {
				return nil, errors.New("temporary GET failure")
			}
			return []byte(`{"id":"provider","status":"completed","video_url":"https://example.test/video.mp4"}`), nil
		},
		save: func(result repository.CanvasAttemptResult) error {
			if result.ProviderTaskID != "provider" || result.Status != "processing" {
				t.Fatal(result)
			}
			if result.ProviderStatus == "completed" {
				saved = true
			}
			return nil
		},
		finalize: func(_ *ModelBilling, status string, _ []byte) error {
			if !saved || status != "completed" {
				t.Fatal("billing before provider fact", status)
			}
			finalized = true
			return nil
		},
		persist: func(_ context.Context, parsed MediaParsedVideoTaskPayload) ([]model.CanvasGenerationOutput, error) {
			if !finalized || parsed.VideoURL == "" {
				t.Fatal("storage before billing")
			}
			stored = true
			return []model.CanvasGenerationOutput{{Role: "primary", StorageObjectID: "video"}}, nil
		},
		wait: func(context.Context) error { return nil },
	}
	result, err := executeCanvasGraphVideo(context.Background(), request, ops)
	if err != nil || result.Status != "completed" || posts != 1 || polls != 2 || !stored ||
		result.ProviderTaskID != "provider" || len(result.Outputs) != 1 {
		t.Fatal(result, posts, polls, err)
	}
}

func TestCanvasGraphVideoRequestBoundary(t *testing.T) {
	if err := validateCanvasGraphVideoRequest(json.RawMessage(`{"model":"video","prompt":"hello"}`)); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{`null`, `[]`, `{}`, `{"model":false}`, `{"model":" "}`,
		`{"model":"video","nested":[{"api_key":"secret"}]}`} {
		if validateCanvasGraphVideoRequest(json.RawMessage(raw)) == nil {
			t.Fatal("unsafe request accepted", raw)
		}
	}
}

func TestCanvasGraphVideoAdmissionRejectsBeforeDatabase(t *testing.T) {
	input := CanvasGraphVideoInput{NodeID: "node", RequestID: "request", Request: json.RawMessage(`{"model":"video"}`)}
	if _, err := StartCurrentUserCanvasGraphVideo(context.Background(), "project", input); err == nil {
		t.Fatal("anonymous video accepted")
	}
	ctx := WithUser(context.Background(), model.AuthUser{ID: "owner"})
	input.Request = json.RawMessage(`{"model":"video","authorization":"private"}`)
	if _, err := StartCurrentUserCanvasGraphVideo(ctx, "project", input); err == nil {
		t.Fatal("credentials accepted")
	}
}

func TestCanvasGraphVideoProviderGETAndBoundedDownload(t *testing.T) {
	fixture := graphVideoTestFile(t)
	calls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != "GET" || r.Header.Get("Authorization") != "Bearer test-key" {
			t.Fatal(r.Method, r.Header)
		}
		switch r.URL.Path {
		case "/v1/videos/provider":
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"id":"provider","status":"completed"}`))
		case "/videos/provider/content":
			w.Write(fixture)
		case "/too-big":
			w.Header().Set("Content-Length", "52428801")
		case "/unavailable":
			w.WriteHeader(404)
		default:
			t.Fatal(r.URL)
		}
	}))
	defer upstream.Close()
	previous := safeProxyHTTPClient
	safeProxyHTTPClient = upstream.Client()
	t.Cleanup(func() { safeProxyHTTPClient = previous })
	channel := model.ModelChannel{ID: "agent-byok:test", BaseURL: upstream.URL, APIKey: "test-key"}
	payload, err := pollCanvasGraphVideo(context.Background(), channel, "video", "provider")
	if err != nil || MediaParseVideoTaskPayload(payload, "video").Status != "completed" {
		t.Fatal(string(payload), err)
	}
	data, err := downloadCanvasGraphVideo(context.Background(), channel, upstream.URL+"/videos/provider/content")
	if err != nil || len(data) != len(fixture) {
		t.Fatal(len(data), err)
	}
	for _, path := range []string{"/too-big", "/unavailable"} {
		if _, err := downloadCanvasGraphVideo(context.Background(), channel, upstream.URL+path); err == nil {
			t.Fatal(path)
		}
	}
	if calls != 4 {
		t.Fatal(calls)
	}
	if _, err := pollCanvasGraphVideo(context.Background(), channel, "video", "../other?key=x"); err == nil {
		t.Fatal("unsafe provider ID reached HTTP")
	}
}

func videoTestOps(payload string) canvasGraphVideoOps {
	return canvasGraphVideoOps{
		execute: func(_ context.Context, request CanvasMediaRequest) ([]byte, int, string, *ModelBilling, error) {
			if request.BillingReady != nil {
				if err := request.BillingReady(""); err != nil {
					return nil, 0, "", nil, err
				}
			}
			return []byte(payload), 200, "application/json", nil, nil
		},
		poll:     func(context.Context, string) ([]byte, error) { return nil, errors.New("GET failed") },
		save:     func(repository.CanvasAttemptResult) error { return nil },
		finalize: func(*ModelBilling, string, []byte) error { return nil },
		persist: func(context.Context, MediaParsedVideoTaskPayload) ([]model.CanvasGenerationOutput, error) {
			return nil, errors.New("storage failed")
		},
		wait: func(context.Context) error { return context.DeadlineExceeded },
	}
}

func TestCanvasGraphVideoUncertaintyRetainsProviderAndNeverRefunds(t *testing.T) {
	for _, payload := range []string{
		`{"id":"provider","status":"processing"}`,
		`{"id":"provider","status":"completed","video_url":"https://example.test/video.mp4"}`,
		`{}`, `not-json`,
	} {
		ops := videoTestOps(payload)
		ops.finalize = func(_ *ModelBilling, status string, _ []byte) error {
			if status != "completed" {
				t.Fatal("uncertainty refunded", status)
			}
			return nil
		}
		result, err := executeCanvasGraphVideo(context.Background(), CanvasMediaRequest{}, ops)
		if err != nil || result.Status != "processing" || result.ErrorCode != "VIDEO_RESULT_UNCONFIRMED" ||
			len(result.Outputs) != 0 {
			t.Fatal("uncertain result became retryable or successful", result, err)
		}
		if payload[0] == '{' && len(payload) > 2 && result.ProviderTaskID != "provider" {
			t.Fatal(result)
		}
	}
}

func TestCanvasGraphVideoFailureAndRefundMustBothBeConfirmed(t *testing.T) {
	for _, refundError := range []error{nil, errors.New("billing unavailable")} {
		ops := videoTestOps(`{"id":"provider","status":"failed","error":"provider rejected"}`)
		saved := false
		ops.save = func(result repository.CanvasAttemptResult) error {
			saved = result.ProviderStatus == "failed" && result.Status == "processing"
			return nil
		}
		ops.finalize = func(_ *ModelBilling, status string, _ []byte) error {
			if !saved || status != "failed" {
				t.Fatal("refund before fact")
			}
			return refundError
		}
		ops.persist = func(context.Context, MediaParsedVideoTaskPayload) ([]model.CanvasGenerationOutput, error) {
			t.Fatal("failed provider output uploaded")
			return nil, nil
		}
		result, err := executeCanvasGraphVideo(context.Background(), CanvasMediaRequest{}, ops)
		want := "failed"
		if refundError != nil {
			want = "processing"
		}
		if err != nil || result.Status != want || result.ProviderStatus != "failed" {
			t.Fatal(result, err)
		}
	}
}

func TestCanvasGraphVideoRejectsConflictingProviderFacts(t *testing.T) {
	for _, payload := range []string{
		`{"id":"provider","status":"failed","video_url":"https://example.test/old.mp4"}`,
		`{"id":"provider","status":"processing","error":"rejected","url":"https://example.test/old.mp4"}`,
	} {
		ops := videoTestOps(payload)
		ops.finalize = func(_ *ModelBilling, status string, _ []byte) error {
			if status != "failed" {
				t.Fatal("error became paid success", status)
			}
			return nil
		}
		result, err := executeCanvasGraphVideo(context.Background(), CanvasMediaRequest{}, ops)
		if err != nil || result.Status != "failed" {
			t.Fatal(result, err)
		}
	}
	ops := videoTestOps(`{"id":"provider","status":"processing"}`)
	ops.wait = func(context.Context) error { return nil }
	ops.poll = func(context.Context, string) ([]byte, error) {
		return []byte(`{"id":"another","status":"completed","video_url":"https://example.test/other.mp4"}`), nil
	}
	ops.finalize = func(*ModelBilling, string, []byte) error { t.Fatal("different provider task billed"); return nil }
	result, err := executeCanvasGraphVideo(context.Background(), CanvasMediaRequest{}, ops)
	if err != nil || result.Status != "processing" || result.ProviderTaskID != "provider" ||
		result.ErrorCode != "VIDEO_RESULT_UNCONFIRMED" {
		t.Fatal(result, err)
	}
}

func TestCanvasGraphVideoCompletedPollRetainsOriginalContentID(t *testing.T) {
	ops := videoTestOps(`{"id":"provider","status":"processing"}`)
	ops.wait = func(context.Context) error { return nil }
	ops.poll = func(context.Context, string) ([]byte, error) {
		return []byte(`{"status":"completed"}`), nil
	}
	ops.persist = func(_ context.Context, parsed MediaParsedVideoTaskPayload) ([]model.CanvasGenerationOutput, error) {
		if parsed.UpstreamTaskID != "provider" {
			t.Fatal("content ID lost", parsed)
		}
		return []model.CanvasGenerationOutput{{Role: "primary", StorageObjectID: "video"}}, nil
	}
	result, err := executeCanvasGraphVideo(context.Background(), CanvasMediaRequest{}, ops)
	if err != nil || result.Status != "completed" {
		t.Fatal(result, err)
	}
}

func TestCanvasGraphVideoDispatchBoundary(t *testing.T) {
	for _, cause := range []error{repository.ErrCanvasAttemptDispatched, errCanvasVideoCancelled} {
		ops := videoTestOps(`{}`)
		ops.save = func(repository.CanvasAttemptResult) error { t.Fatal("duplicate/cancel overwrote outcome"); return nil }
		result, err := executeCanvasGraphVideo(context.Background(), CanvasMediaRequest{
			BillingReady: func(string) error { return cause },
		}, ops)
		if errors.Is(cause, repository.ErrCanvasAttemptDispatched) {
			if !errors.Is(err, cause) {
				t.Fatal(err)
			}
		} else if err != nil || result.Status != "cancelled" {
			t.Fatal(result, err)
		}
	}
	for _, sent := range []bool{false, true} {
		ops := videoTestOps(`{}`)
		ops.execute = func(_ context.Context, request CanvasMediaRequest) ([]byte, int, string, *ModelBilling, error) {
			if sent {
				if err := request.BillingReady(""); err != nil {
					t.Fatal(err)
				}
			}
			return nil, 0, "", nil, context.DeadlineExceeded
		}
		result, err := executeCanvasGraphVideo(context.Background(), CanvasMediaRequest{}, ops)
		want := "failed"
		if sent {
			want = "processing"
		}
		if err != nil || result.Status != want {
			t.Fatal("BYOK dispatch uncertainty lost", result, err)
		}
	}
}

func TestCanvasGraphVideoDownloadDoesNotLeakCredentialsOrFollowRedirects(t *testing.T) {
	calls := 0
	public := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("Authorization") != "" || r.Header.Get("x-goog-api-key") != "" {
			t.Error("provider credentials leaked to another origin")
		}
		w.Write([]byte("video"))
	}))
	defer public.Close()
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, public.URL, http.StatusFound)
	}))
	defer provider.Close()
	previous := safeProxyHTTPClient
	safeProxyHTTPClient = public.Client()
	t.Cleanup(func() { safeProxyHTTPClient = previous })
	channel := model.ModelChannel{ID: "agent-byok:test", BaseURL: provider.URL, APIKey: "private"}
	if _, err := downloadCanvasGraphVideo(context.Background(), channel, provider.URL); err == nil || calls != 0 {
		t.Fatal("protected redirect followed", calls, err)
	}
	if _, err := downloadCanvasGraphVideo(context.Background(), channel, public.URL); err != nil || calls != 1 {
		t.Fatal(calls, err)
	}
}

func TestCanvasGraphVideoProviderFactSaveFailureStopsSettlement(t *testing.T) {
	ops := videoTestOps(`{"id":"provider","status":"completed","video_url":"https://example.test/video.mp4"}`)
	failed := errors.New("database write failed")
	ops.save = func(repository.CanvasAttemptResult) error { return failed }
	ops.finalize = func(*ModelBilling, string, []byte) error { t.Fatal("billed before fact save"); return nil }
	if _, err := executeCanvasGraphVideo(context.Background(), CanvasMediaRequest{}, ops); !errors.Is(err, failed) {
		t.Fatal(err)
	}
}

func TestCanvasGraphVideoLostCreateResponseRetainsKnownProviderID(t *testing.T) {
	ops := videoTestOps(`{}`)
	ops.execute = func(_ context.Context, request CanvasMediaRequest) ([]byte, int, string, *ModelBilling, error) {
		if err := request.BillingReady("bill"); err != nil {
			t.Fatal(err)
		}
		return []byte(`{"id":"provider","status":"processing"}`), 200, "application/json",
			&ModelBilling{Charge: model.BillingCharge{ID: "bill", Status: model.BillingAwaitingUsage}},
			errors.New("local processing failed after provider accepted")
	}
	result, err := executeCanvasGraphVideo(context.Background(), CanvasMediaRequest{}, ops)
	if err != nil || result.Status != "processing" || result.ProviderTaskID != "provider" || result.BillingID != "bill" {
		t.Fatal("known identity lost", result, err)
	}
}

func TestCanvasGraphVideoUnrefundedPreparationErrorRemainsUnconfirmed(t *testing.T) {
	result := canvasGraphVideoRequestFailure(errors.New("claim failed, refund unavailable"),
		&ModelBilling{Charge: model.BillingCharge{ID: "bill", Status: model.BillingReserved}}, false)
	if result.Status != "processing" || result.ErrorCode != "VIDEO_RESULT_UNCONFIRMED" {
		t.Fatal("unresolved billing enabled another request", result)
	}
}

func TestCanvasGraphVideoCreateFailureWaitsForFactPersistence(t *testing.T) {
	canvasAgentDiagnosticTestLogs(t)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"id":"provider","status":"failed","error":"rejected"}`))
	}))
	defer upstream.Close()
	previous := safeProxyHTTPClient
	safeProxyHTTPClient = upstream.Client()
	t.Cleanup(func() { safeProxyHTTPClient = previous })
	request := CanvasMediaRequest{User: model.AuthUser{ID: "owner"}, BYOK: true,
		Channel: model.ModelChannel{ID: "agent-byok:test", BaseURL: upstream.URL}, Model: "video",
		Endpoint: "/videos", Body: []byte(`{"model":"video","prompt":"hello"}`), ContentType: "application/json",
		DeferVideoBilling: true}
	payload, _, _, _, err := ExecuteCanvasMediaRequest(context.Background(), request)
	if err != nil || parseCanvasGraphVideoPayload(payload, "video").Status != "failed" {
		t.Fatal("failure refunded before provider fact save", string(payload), err)
	}
	request.DeferVideoBilling = false
	if _, _, _, _, err := ExecuteCanvasMediaRequest(context.Background(), request); err == nil {
		t.Fatal("existing caller rejection behavior changed")
	}
}
