package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/hurtener/Harbor/sdk/artifacts"
	"github.com/hurtener/Harbor/sdk/config"
)

func canvasAgentResultTestStore(t *testing.T) artifacts.ArtifactStore {
	t.Helper()
	store, err := artifacts.Open(context.Background(), config.ArtifactsConfig{Driver: "inmem"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close(context.Background()) })
	return store
}

func TestCanvasAgentResultRecoversFullExchangeAcrossRuns(t *testing.T) {
	ctx := context.Background()
	store := canvasAgentResultTestStore(t)
	scope := artifacts.ArtifactScope{TenantID: "tenant", UserID: "user", SessionID: "session", TaskID: "first-run"}
	exchange := map[string]any{
		"action":    AgentAction{Name: "create_text_node", Arguments: map[string]any{"title": "完整内容", "content": strings.Repeat("剧本中文正文", 2500)}},
		"result":    AgentToolResult{"ok": false, "message": strings.Repeat("错误详情", 1000)},
		"assistant": "必须保留的助手消息", "error": "upstream failed", "historical": true,
	}
	encoded, err := json.Marshal(exchange)
	if err != nil {
		t.Fatal(err)
	}
	ref, err := store.PutBytes(ctx, scope, encoded, artifacts.PutOpts{Namespace: "exchange", MimeType: "application/json"})
	if err != nil {
		t.Fatal(err)
	}
	scope.TaskID = "next-run"
	exec := agentTestExecution()
	exec.ReadResult = func(ctx context.Context, id string, offset int) (AgentToolResult, error) {
		return readCanvasAgentResult(ctx, store, scope, id, offset)
	}
	var recovered strings.Builder
	offset := 0
	for {
		results, err := ExecuteAgentActions(ctx, exec, []AgentAction{{Name: "read_result", Arguments: map[string]any{"artifactId": ref.ID, "offset": float64(offset)}}})
		if err != nil {
			t.Fatal(err)
		}
		page := results[0]
		text, ok := page["text"].(string)
		if !ok || !utf8.ValidString(text) || len(text) > canvasAgentResultPageBytes || page["ok"] != true || page["artifactId"] != ref.ID || page["offset"] != offset || page["totalBytes"] != len(encoded) {
			t.Fatalf("invalid bounded page: %#v", page)
		}
		recovered.WriteString(text)
		next := page["nextOffset"].(int)
		if next != offset+len(text) {
			t.Fatalf("incorrect byte offset: %d -> %d (%d bytes)", offset, next, len(text))
		}
		if page["done"] == true {
			if next != len(encoded) {
				t.Fatal("premature final page")
			}
			break
		}
		if next <= offset {
			t.Fatal("reader made no progress")
		}
		offset = next
	}
	if recovered.String() != string(encoded) {
		t.Fatal("full exchange was not recovered byte-for-byte")
	}
	last, err := readCanvasAgentResult(ctx, store, scope, ref.ID, len(encoded))
	if err != nil || last["text"] != "" || last["done"] != true || last["nextOffset"] != len(encoded) {
		t.Fatalf("invalid EOF page: %#v %v", last, err)
	}
}

func TestCanvasAgentResultPreservesChinesePageBoundaries(t *testing.T) {
	ctx := context.Background()
	store := canvasAgentResultTestStore(t)
	scope := artifacts.ArtifactScope{TenantID: "tenant", UserID: "user", SessionID: "session"}
	text := strings.Repeat("a", 4095) + "中文尾页"
	ref, err := store.PutText(ctx, scope, text, artifacts.PutOpts{})
	if err != nil {
		t.Fatal(err)
	}
	first, err := readCanvasAgentResult(ctx, store, scope, ref.ID, 0)
	if err != nil || first["nextOffset"] != 4095 || first["text"] != text[:4095] || first["done"] != false {
		t.Fatalf("UTF-8 first page: %#v %v", first, err)
	}
	last, err := readCanvasAgentResult(ctx, store, scope, ref.ID, 4095)
	if err != nil || last["text"] != "中文尾页" || last["done"] != true || last["nextOffset"] != len(text) {
		t.Fatalf("UTF-8 last page: %#v %v", last, err)
	}
	for _, offset := range []int{-1, 4096, 4097, len(text) + 1} {
		if result, err := readCanvasAgentResult(ctx, store, scope, ref.ID, offset); err == nil || result != nil {
			t.Fatalf("accepted invalid offset %d: %#v %v", offset, result, err)
		}
	}
}

func TestCanvasAgentResultRejectsOtherIdentitiesAndMissingArtifacts(t *testing.T) {
	ctx := context.Background()
	store := canvasAgentResultTestStore(t)
	scope := artifacts.ArtifactScope{TenantID: "tenant", UserID: "user", SessionID: "session", TaskID: "run"}
	ref, err := store.PutText(ctx, scope, "private full exchange", artifacts.PutOpts{})
	if err != nil {
		t.Fatal(err)
	}
	for _, denied := range []artifacts.ArtifactScope{
		{TenantID: "other-tenant", UserID: "user", SessionID: "session"},
		{TenantID: "tenant", UserID: "other-user", SessionID: "session"},
		{TenantID: "tenant", UserID: "user", SessionID: "other-session"},
		{TenantID: "tenant", SessionID: "session"},
	} {
		if result, err := readCanvasAgentResult(ctx, store, denied, ref.ID, 0); err == nil || result != nil {
			t.Fatalf("cross-scope read succeeded for %+v: %#v %v", denied, result, err)
		}
	}
	if result, err := readCanvasAgentResult(ctx, store, scope, "missing", 0); !errors.Is(err, artifacts.ErrNotFound) || result != nil {
		t.Fatalf("missing artifact: %#v %v", result, err)
	}
	ctx, cancel := context.WithCancel(ctx)
	cancel()
	if result, err := readCanvasAgentResult(ctx, store, scope, ref.ID, 0); !errors.Is(err, context.Canceled) || result != nil {
		t.Fatalf("cancelled read: %#v %v", result, err)
	}
}

type canvasAgentFailingResultStore struct {
	artifacts.ArtifactStore
	err error
}

func (s canvasAgentFailingResultStore) Get(context.Context, artifacts.ArtifactScope, string) ([]byte, bool, error) {
	return nil, false, s.err
}

func TestCanvasAgentResultPropagatesScopeErrors(t *testing.T) {
	scope := artifacts.ArtifactScope{TenantID: "tenant", UserID: "user", SessionID: "session"}
	store := canvasAgentFailingResultStore{err: artifacts.ErrScopeMismatch}
	result, err := readCanvasAgentResult(context.Background(), store, scope, "result", 0)
	if result != nil || !errors.Is(err, artifacts.ErrScopeMismatch) {
		t.Fatalf("scope error swallowed: %#v %v", result, err)
	}
}
