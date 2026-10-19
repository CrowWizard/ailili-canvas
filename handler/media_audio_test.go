package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestExtractMediaAudioStoredSourceRequests(t *testing.T) {
	for _, item := range []struct {
		name string
		body string
		status int
	}{
		{"anonymous", `{"storageKey":"server:private"}`, http.StatusUnauthorized},
		{"external_url", `{"storageKey":"https://private.invalid/movie.mov"}`, http.StatusOK},
		{"embedded_url", `{"storageKey":"server:https://private.invalid/movie.mov"}`, http.StatusOK},
		{"missing_key", `{}`, http.StatusOK},
		{"unknown_field", `{"url":"https://private.invalid/movie.mov"}`, http.StatusOK},
		{"wrong_type", `{"storageKey":123}`, http.StatusOK},
		{"trailing_value", `{"storageKey":"server:private"} {}`, http.StatusOK},
		{"oversize_json", `{"storageKey":"` + strings.Repeat("x", 64<<10) + `"}`, http.StatusOK},
	} {
		t.Run(item.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/api/media/extract-audio", strings.NewReader(item.body))
			request.Header.Set("Content-Type", "application/json; charset=utf-8")
			recorder := httptest.NewRecorder()
			ExtractMediaAudio(recorder, request)
			var payload struct {
				Code int `json:"code"`
				Msg string `json:"msg"`
			}
			if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
				t.Fatal(err)
			}
			if recorder.Code != item.status || payload.Code != 1 || recorder.Header().Get("Content-Type") != "application/json" || recorder.Header().Get("X-Audio-Duration-Ms") != "" {
				t.Fatalf("invalid source returned audio or wrong error: status=%d headers=%v body=%s", recorder.Code, recorder.Header(), recorder.Body.String())
			}
			if strings.Contains(payload.Msg, "private.invalid") || strings.Contains(payload.Msg, "ffmpeg version") {
				t.Fatalf("unsafe source error: %s", payload.Msg)
			}
		})
	}
}

func TestExtractMediaAudioMultipart(t *testing.T) {
	for _, binary := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(binary); err != nil {
			t.Skipf("%s is required for multipart audio extraction coverage", binary)
		}
	}
	for _, withAudio := range []bool{true, false} {
		name := "without_audio"
		if withAudio {
			name = "with_audio"
		}
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			path := filepath.Join(t.TempDir(), "upload.mp4")
			args := []string{"-nostdin", "-v", "error", "-f", "lavfi", "-i", "color=c=blue:s=32x32:r=10:d=1"}
			if withAudio {
				args = append(args, "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=44100:duration=1", "-c:a", "aac")
			}
			args = append(args, "-c:v", "mpeg4", "-t", "1", path)
			if output, err := exec.CommandContext(ctx, "ffmpeg", args...).CombinedOutput(); err != nil {
				t.Fatalf("create upload fixture: %v: %s", err, output)
			}
			file, err := os.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer file.Close()
			var body bytes.Buffer
			writer := multipart.NewWriter(&body)
			part, err := writer.CreateFormFile("file", "upload.mp4")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := io.Copy(part, file); err != nil {
				t.Fatal(err)
			}
			if err := writer.Close(); err != nil {
				t.Fatal(err)
			}
			request := httptest.NewRequest(http.MethodPost, "/api/media/extract-audio", &body).WithContext(ctx)
			request.Header.Set("Content-Type", writer.FormDataContentType())
			recorder := httptest.NewRecorder()
			ExtractMediaAudio(recorder, request)
			if !withAudio {
				var payload struct {
					Code int `json:"code"`
					Msg string `json:"msg"`
				}
				if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
					t.Fatal(err)
				}
				if payload.Code != 1 || payload.Msg != "视频没有可用音轨" || recorder.Header().Get("X-Audio-Duration-Ms") != "" {
					t.Fatalf("missing track must not succeed: headers=%v body=%s", recorder.Header(), recorder.Body.String())
				}
				return
			}
			duration, err := strconv.ParseInt(recorder.Header().Get("X-Audio-Duration-Ms"), 10, 64)
			data := recorder.Body.Bytes()
			if recorder.Code != http.StatusOK || recorder.Header().Get("Content-Type") != "audio/wav" || recorder.Header().Get("Cache-Control") != "no-store" || recorder.Header().Get("Content-Length") != strconv.Itoa(len(data)) || err != nil || duration < 900 || duration > 1100 || len(data) < 44 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
				t.Fatalf("multipart audio response regressed: status=%d headers=%v bytes=%d", recorder.Code, recorder.Header(), len(data))
			}
		})
	}
}
