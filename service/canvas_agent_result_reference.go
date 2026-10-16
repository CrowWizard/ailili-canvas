package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/hurtener/Harbor/sdk/artifacts"
)

const canvasAgentResultPageBytes = 4096

func canvasAgentResultOffset(value any) (int, bool) {
	maxInt := int(^uint(0) >> 1)
	switch number := value.(type) {
	case int:
		return number, number >= 0
	case int64:
		if number >= 0 && number <= int64(maxInt) {
			return int(number), true
		}
	case float64:
		// The rounded float64 representation of maxInt may exceed int's range.
		if number >= 0 && number < float64(maxInt)+1 && math.Trunc(number) == number {
			return int(number), true
		}
	}
	return 0, false
}

// readCanvasAgentResult resolves only the caller's identity triple. TaskID is
// provenance, so a later run in the same session can recover an earlier result.
func readCanvasAgentResult(ctx context.Context, store artifacts.ArtifactStore, scope artifacts.ArtifactScope, id string, offset int) (AgentToolResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if store == nil {
		return nil, errors.New("read_result: artifact store is unavailable")
	}
	if err := scope.Validate(); err != nil {
		return nil, fmt.Errorf("read_result: %w", err)
	}
	if strings.TrimSpace(id) == "" {
		return nil, errors.New("read_result: artifactId is required")
	}
	if offset < 0 {
		return nil, errors.New("read_result: offset must be nonnegative")
	}
	data, found, err := store.Get(ctx, scope, id)
	if err != nil {
		return nil, fmt.Errorf("read_result: %w", err)
	}
	if !found {
		return nil, fmt.Errorf("read_result: %w", artifacts.ErrNotFound)
	}
	if offset > len(data) {
		return nil, errors.New("read_result: offset exceeds artifact size")
	}
	if offset < len(data) && !utf8.RuneStart(data[offset]) {
		return nil, errors.New("read_result: offset is not a UTF-8 character boundary")
	}
	next := len(data)
	if len(data)-offset > canvasAgentResultPageBytes {
		next = offset + canvasAgentResultPageBytes
		for next > offset && !utf8.RuneStart(data[next]) {
			next--
		}
	}
	page := data[offset:next]
	if !utf8.Valid(page) {
		return nil, errors.New("read_result: artifact page is not valid UTF-8")
	}
	return AgentToolResult{
		"ok": true, "artifactId": id, "text": string(page),
		"offset": offset, "nextOffset": next, "totalBytes": len(data), "done": next == len(data),
	}, nil
}
