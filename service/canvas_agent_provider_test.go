package service

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestAgentProviderStreamReportsUpstreamError(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"已开始\"}}]}\r\n\r\n")
		w.(http.Flusher).Flush()
		_, _ = io.WriteString(w, "data: {\"error\":{\"message\":\"上游模型服务暂时不可用。责任方：OpenAI。\",\"type\":\"upstream_error\"}}\r\n\r\n")
	}))
	defer upstream.Close()
	response, err := upstream.Client().Get(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	downstream := httptest.NewRecorder()
	downstream.Header().Set("Content-Type", response.Header.Get("Content-Type"))
	err = copyAgentProviderBody(downstream, response.Body)
	if err == nil || !strings.Contains(err.Error(), "责任方：OpenAI") {
		t.Fatalf("expected upstream stream failure despite HTTP 200, got %v", err)
	}
	if !strings.Contains(downstream.Body.String(), "已开始") || !strings.Contains(downstream.Body.String(), "upstream_error") {
		t.Fatalf("model consumer lost streamed text or error: %s", downstream.Body.String())
	}
}

func TestAgentProviderStreamPreservesSuccessfulEvents(t *testing.T) {
	stream := ": heartbeat\n\ndata: {\"choices\":[{\"delta\":{\"content\":\"正文含 error 字样\"}}]}\n\ndata: {\"error\":null,\"choices\":[],\"usage\":{\"total_tokens\":12}}\n\ndata: [DONE]\n\n"
	downstream := httptest.NewRecorder()
	downstream.Header().Set("Content-Type", "text/event-stream")
	if err := copyAgentProviderBody(downstream, strings.NewReader(stream)); err != nil {
		t.Fatal(err)
	}
	if downstream.Body.String() != stream {
		t.Fatal("successful stream was altered")
	}
}

func TestAgentProviderStreamPreservesTransportFailure(t *testing.T) {
	failure := errors.New("connection interrupted")
	downstream := httptest.NewRecorder()
	downstream.Header().Set("Content-Type", "text/event-stream")
	if err := copyAgentProviderBody(downstream, io.MultiReader(strings.NewReader("data: {\"choices\":[]}\n\n"), agentFailedReader{failure})); !errors.Is(err, failure) {
		t.Fatalf("expected transport failure, got %v", err)
	}
}

type agentFailedReader struct{ err error }

func (r agentFailedReader) Read([]byte) (int, error) { return 0, r.err }

func TestAgentInferenceRetriesRejectedRequest(t *testing.T) {
	var attempts atomic.Int32
	const input = `{"model":"text-model","messages":[{"role":"user","content":"保留完整对白"}]}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil || string(body) != input {
			t.Errorf("retry changed inference input: body=%q err=%v", body, err)
		}
		switch attempts.Add(1) {
		case 1:
			w.WriteHeader(http.StatusGatewayTimeout)
		case 2:
			w.WriteHeader(http.StatusServiceUnavailable)
		default:
			_, _ = io.WriteString(w, `{"result":"完整对白"}`)
		}
	}))
	defer server.Close()
	request, err := http.NewRequest(http.MethodPost, server.URL, strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	response, err := doAgentInferenceRequest(server.Client(), request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil || response.StatusCode != http.StatusOK || string(body) != `{"result":"完整对白"}` || attempts.Load() != 3 {
		t.Fatalf("retry result status=%d body=%q attempts=%d err=%v", response.StatusCode, body, attempts.Load(), err)
	}
}

func TestAgentInferenceExhaustionPreservesProviderResponse(t *testing.T) {
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		w.WriteHeader(http.StatusBadGateway)
		_, _ = io.WriteString(w, `{"error":"provider unavailable"}`)
	}))
	defer server.Close()
	request, err := http.NewRequest(http.MethodPost, server.URL, strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	response, err := doAgentInferenceRequest(server.Client(), request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil || response.StatusCode != http.StatusBadGateway || string(body) != `{"error":"provider unavailable"}` || attempts.Load() != 3 {
		t.Fatalf("exhaustion lost final response: status=%d body=%q attempts=%d err=%v", response.StatusCode, body, attempts.Load(), err)
	}
}

func TestAgentInferenceDoesNotRetryPermanentRejections(t *testing.T) {
	for _, status := range []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusPaymentRequired, http.StatusForbidden, http.StatusNotFound, http.StatusUnprocessableEntity, http.StatusTooManyRequests} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			var attempts atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				attempts.Add(1)
				w.WriteHeader(status)
			}))
			defer server.Close()
			request, err := http.NewRequest(http.MethodPost, server.URL, strings.NewReader(`{}`))
			if err != nil {
				t.Fatal(err)
			}
			response, err := doAgentInferenceRequest(server.Client(), request)
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			if response.StatusCode != status || attempts.Load() != 1 {
				t.Fatalf("permanent rejection replayed: status=%d attempts=%d", response.StatusCode, attempts.Load())
			}
		})
	}
}

func TestAgentInferenceCancellationStopsBackoff(t *testing.T) {
	var attempts atomic.Int32
	firstRequest := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if attempts.Add(1) == 1 {
			close(firstRequest)
		}
		w.WriteHeader(http.StatusGatewayTimeout)
	}))
	defer server.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, server.URL, strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		response, err := doAgentInferenceRequest(server.Client(), request)
		if response != nil {
			response.Body.Close()
		}
		done <- err
	}()
	select {
	case <-firstRequest:
		cancel()
	case <-time.After(3 * time.Second):
		t.Fatal("first request did not arrive")
	}
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) || attempts.Load() != 1 {
			t.Fatalf("cancelled request replayed: attempts=%d err=%v", attempts.Load(), err)
		}
	case <-time.After(time.Second):
		t.Fatal("cancel did not interrupt backoff")
	}
}

func TestAgentInferenceDoesNotReplayStartedStream(t *testing.T) {
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"已开始\"}}]}\n\n")
		w.(http.Flusher).Flush()
		_, _ = io.WriteString(w, "data: {\"error\":{\"message\":\"provider timeout\"}}\n\n")
	}))
	defer server.Close()
	request, err := http.NewRequest(http.MethodPost, server.URL, strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	response, err := doAgentInferenceRequest(server.Client(), request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	downstream := httptest.NewRecorder()
	downstream.Header().Set("Content-Type", response.Header.Get("Content-Type"))
	err = copyAgentProviderBody(downstream, response.Body)
	if err == nil || !strings.Contains(err.Error(), "provider timeout") || !strings.Contains(downstream.Body.String(), "已开始") || attempts.Load() != 1 {
		t.Fatalf("started stream was hidden or replayed: body=%q attempts=%d err=%v", downstream.Body.String(), attempts.Load(), err)
	}
}
