package service

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
)

const StorageMediaBatchLimit = 100

var ErrMediaBatchIDs = errors.New("media batch requires between 1 and 100 unique file IDs")

type StorageMediaBatchError struct {
	Status int    `json:"status"`
	Msg    string `json:"msg"`
}

type StorageMediaAccessBatch struct {
	Items  map[string]StorageMediaAccess     `json:"items"`
	Errors map[string]StorageMediaBatchError `json:"errors"`
}

type StorageThumbnailStatus struct {
	Status string `json:"status"`
}

type StorageThumbnailStatusBatch struct {
	Items  map[string]StorageThumbnailStatus `json:"items"`
	Errors map[string]StorageMediaBatchError `json:"errors"`
}

func uniqueStorageMediaIDs(ids []string) ([]string, error) {
	unique := make([]string, 0, min(len(ids), StorageMediaBatchLimit))
	seen := make(map[string]bool, cap(unique))
	for _, id := range ids {
		if strings.TrimSpace(id) == "" || len(id) > 512 {
			return nil, ErrMediaBatchIDs
		}
		if !seen[id] {
			if len(unique) == StorageMediaBatchLimit {
				return nil, ErrMediaBatchIDs
			}
			seen[id] = true
			unique = append(unique, id)
		}
	}
	if len(unique) == 0 {
		return nil, ErrMediaBatchIDs
	}
	return unique, nil
}

// readableStorageObjectBatch shares the single-file ACL rules, with one active-user,
// one object and (for non-owned files) one catalog query for the entire request.
func readableStorageObjectBatch(ctx context.Context, ids []string) (map[string]model.StorageObject, map[string]StorageMediaBatchError, error) {
	auth, ok := UserFromContext(ctx)
	if !ok || auth.ID == "" {
		return nil, nil, ErrMediaAuthentication
	}
	hash, _ := ctx.Value(mediaSessionContextKey{}).(string)
	if hash == "" {
		return nil, nil, ErrMediaForbidden
	}
	user, err := activeMediaUser(auth.ID)
	if err != nil {
		return nil, nil, err
	}
	objects, err := repository.StorageObjectsForAccess(ids)
	if err != nil {
		return nil, nil, err
	}
	identities := make(map[string][]string)
	for id, object := range objects {
		if object.CreatedBy != user.ID && user.Role != model.UserRoleAdmin {
			identities[id] = storageObjectIdentityURLs(object)
		}
	}
	published, err := repository.StorageObjectsPublishedInCatalog(identities)
	if err != nil {
		return nil, nil, err
	}
	denied := make(map[string]StorageMediaBatchError)
	for _, id := range ids {
		object, exists := objects[id]
		if !exists || (object.CreatedBy != user.ID && user.Role != model.UserRoleAdmin && !published[id]) {
			delete(objects, id)
			denied[id] = StorageMediaBatchError{Status: http.StatusForbidden, Msg: "无权访问该媒体"}
		}
	}
	return objects, denied, nil
}

// IssueStorageObjectAccessBatch issues independent browser-only session-bound tickets.
func IssueStorageObjectAccessBatch(ctx context.Context, ids []string) (StorageMediaAccessBatch, error) {
	ids, err := uniqueStorageMediaIDs(ids)
	if err != nil {
		return StorageMediaAccessBatch{}, err
	}
	objects, denied, err := readableStorageObjectBatch(ctx, ids)
	if err != nil {
		return StorageMediaAccessBatch{}, err
	}
	result := StorageMediaAccessBatch{Items: make(map[string]StorageMediaAccess, len(objects)), Errors: denied}
	current := time.Now()
	for id := range objects {
		access, err := issueStorageObjectAccess(ctx, id, MediaPurposeBrowser, current)
		if err != nil {
			return StorageMediaAccessBatch{}, err
		}
		result.Items[id] = access
	}
	return result, nil
}

// StorageObjectThumbnailStatuses only reads durable job state after checking each
// object's current ACL. It never queues, renders or otherwise changes a job.
func StorageObjectThumbnailStatuses(ctx context.Context, ids []string) (StorageThumbnailStatusBatch, error) {
	ids, err := uniqueStorageMediaIDs(ids)
	if err != nil {
		return StorageThumbnailStatusBatch{}, err
	}
	objects, denied, err := readableStorageObjectBatch(ctx, ids)
	if err != nil {
		return StorageThumbnailStatusBatch{}, err
	}
	allowed := make([]string, 0, len(objects))
	for id := range objects {
		allowed = append(allowed, id)
	}
	statuses, err := repository.StorageThumbnailStatuses(allowed)
	if err != nil {
		return StorageThumbnailStatusBatch{}, err
	}
	result := StorageThumbnailStatusBatch{Items: make(map[string]StorageThumbnailStatus, len(objects)), Errors: denied}
	for id := range objects {
		status := statuses[id]
		if status == "" {
			status = "pending"
		}
		result.Items[id] = StorageThumbnailStatus{Status: status}
	}
	return result, nil
}
