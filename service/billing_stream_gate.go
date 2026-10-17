package service

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

// BillingStreamGate keeps a successful stream completion invisible until its
// caller has settled billing. Earlier complete SSE frames still flow live.
// The upstream decoder must read the original stream (for example with TeeReader),
// not this gate: provider failure and usage events remain authoritative there.
type BillingStreamGate struct {
	http.ResponseWriter
	frame     []byte
	lineStart int
	mode      byte
	holding   bool
	released  bool
	err       error
}

func NewBillingStreamGate(w http.ResponseWriter) *BillingStreamGate {
	return &BillingStreamGate{ResponseWriter: w}
}

func (g *BillingStreamGate) Write(p []byte) (int, error) {
	if g.released {
		return g.ResponseWriter.Write(p)
	}
	if g.err != nil {
		return 0, g.err
	}
	for i, b := range p {
		if len(g.frame) >= textResponseLimit {
			g.err = errors.New("unsettled stream completion exceeds limit")
			return i, g.err
		}
		if len(g.frame) == cap(g.frame) {
			capacity := max(4096, cap(g.frame)*2)
			if capacity > textResponseLimit {
				capacity = textResponseLimit
			}
			frame := make([]byte, len(g.frame), capacity)
			copy(frame, g.frame)
			g.frame = frame
		}
		g.frame = append(g.frame, b)
		if g.mode == 0 && b != ' ' && b != '\t' && b != '\r' && b != '\n' {
			g.mode = 's'
			if b == '{' || b == '[' {
				// Compatible providers may return complete native JSON despite stream=true.
				g.mode = 'j'
			}
		}
		if g.holding || g.mode != 's' || b != '\n' {
			continue
		}
		line := g.frame[g.lineStart : len(g.frame)-1]
		g.lineStart = len(g.frame)
		if len(line) != 0 && !(len(line) == 1 && line[0] == '\r') {
			continue
		}
		if billingStreamTerminal(g.frame) {
			g.holding = true
			continue
		}
		if err := g.writeFrame(g.frame); err != nil {
			g.err = err
			return i + 1, err
		}
		g.frame = g.frame[:0]
		g.lineStart = 0
	}
	return len(p), nil
}

func (g *BillingStreamGate) writeFrame(frame []byte) error {
	n, err := g.ResponseWriter.Write(frame)
	if err == nil && n != len(frame) {
		err = io.ErrShortWrite
	}
	return err
}

func (g *BillingStreamGate) Flush() {
	if f, ok := g.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Commit releases held completion and final usage bytes only after settlement.
func (g *BillingStreamGate) Commit() error {
	if g.err != nil {
		return g.err
	}
	if g.released {
		return nil
	}
	if len(g.frame) > 0 {
		if g.err = g.writeFrame(g.frame); g.err != nil {
			return g.err
		}
	}
	g.Discard()
	g.Flush()
	return nil
}

// Discard drops held terminal bytes and permits an error to be written directly
// through this writer. It must be called before writing a settlement failure.
func (g *BillingStreamGate) Discard() {
	g.frame = nil
	g.lineStart = 0
	g.holding = false
	g.released = true
	g.err = nil
}

func billingStreamTerminal(frame []byte) bool {
	// Most frames contain only deltas; do not decode their potentially large text.
	if !bytes.Contains(frame, []byte("[DONE]")) && !bytes.Contains(frame, []byte("finish_reason")) && !bytes.Contains(frame, []byte("finishReason")) && !bytes.Contains(frame, []byte("response.completed")) && !bytes.Contains(frame, []byte("response.failed")) && !bytes.Contains(frame, []byte("response.incomplete")) && !bytes.Contains(frame, []byte("response.cancelled")) && !bytes.Contains(frame, []byte("response.done")) {
		return false
	}
	terminal := false
	for remaining := frame; len(remaining) > 0; {
		line, rest, _ := bytes.Cut(remaining, []byte("\n"))
		remaining = rest
		if bytes.HasPrefix(line, []byte("event:")) {
			switch string(bytes.TrimSpace(bytes.TrimPrefix(line, []byte("event:")))) {
			case "response.completed", "response.failed", "response.incomplete", "response.cancelled", "response.done":
				return true
			}
		}
	}
	_ = readAgentSSE(bytes.NewReader(frame), func(data []byte) error {
		if bytes.Equal(data, []byte("[DONE]")) {
			terminal = true
			return nil
		}
		var event struct {
			Type    string `json:"type"`
			Choices []struct {
				FinishReason string `json:"finish_reason"`
			} `json:"choices"`
			Candidates []struct {
				FinishReason string `json:"finishReason"`
			} `json:"candidates"`
		}
		if json.Unmarshal(data, &event) != nil {
			return nil
		}
		switch event.Type {
		case "response.completed", "response.failed", "response.incomplete", "response.cancelled", "response.done":
			terminal = true
		}
		for _, choice := range event.Choices {
			terminal = terminal || choice.FinishReason != ""
		}
		for _, candidate := range event.Candidates {
			terminal = terminal || (candidate.FinishReason != "" && candidate.FinishReason != "FINISH_REASON_UNSPECIFIED")
		}
		return nil
	})
	return terminal
}
