package service

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/CrowWizard/canvas/model"
)

func TestStorageMediaBatchBoundsUniqueIDs(t *testing.T) {
	ids := make([]string, StorageMediaBatchLimit)
	for index := range ids {
		ids[index] = fmt.Sprintf("object-%d", index)
	}
	unique, err := uniqueStorageMediaIDs(append(ids, ids...))
	if err != nil || len(unique) != StorageMediaBatchLimit {
		t.Fatalf("duplicates incorrectly consume the batch limit: %d %v", len(unique), err)
	}
	for _, invalid := range [][]string{nil, {}, {""}, {" "}, append(ids, "one-too-many")} {
		if _, err := uniqueStorageMediaIDs(invalid); !errors.Is(err, ErrMediaBatchIDs) {
			t.Fatalf("invalid IDs accepted: %v err=%v", invalid, err)
		}
	}
}

func TestStorageMediaBatchesRequireBoundBrowserSessionBeforeDatabaseAccess(t *testing.T) {
	for _, ctx := range []context.Context{context.Background(), WithUser(context.Background(), model.AuthUser{ID: "user"})} {
		want := ErrMediaAuthentication
		if _, ok := UserFromContext(ctx); ok {
			want = ErrMediaForbidden
		}
		if _, err := IssueStorageObjectAccessBatch(ctx, []string{"object"}); !errors.Is(err, want) {
			t.Fatalf("unbound access request: %v", err)
		}
		if _, err := StorageObjectThumbnailStatuses(ctx, []string{"object"}); !errors.Is(err, want) {
			t.Fatalf("unbound status request: %v", err)
		}
	}
}
