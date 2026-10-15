package service

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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
