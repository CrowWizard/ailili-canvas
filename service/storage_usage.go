package service

import (
	"context"
	"errors"
	"strings"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
)

type StorageFilePage struct {
	Items       []StorageFileItem `json:"items"`
	Total       int64             `json:"total"`
	Page        int               `json:"page"`
	PageSize    int               `json:"pageSize"`
	Bytes       int64             `json:"bytes"`
	ObjectCount int64             `json:"objectCount"`
}

type StorageProjectPage struct {
	Items    []repository.StorageProject `json:"items"`
	Total    int64                       `json:"total"`
	Page     int                         `json:"page"`
	PageSize int                         `json:"pageSize"`
}

func CurrentUserStorageCategories(ctx context.Context) ([]repository.StorageCategory, error) {
	user, ok := UserFromContext(ctx)
	if !ok || user.ID == "" {
		return nil, errors.New("请先登录")
	}
	return repository.ReadStorageCategories(ctx, user.ID)
}

func CurrentUserStorageProjects(ctx context.Context, q model.Query) (StorageProjectPage, error) {
	user, ok := UserFromContext(ctx)
	if !ok || user.ID == "" {
		return StorageProjectPage{}, errors.New("请先登录")
	}
	q.Normalize()
	items, total, err := repository.ReadStorageProjects(ctx, user.ID, q)
	return StorageProjectPage{Items: items, Total: total, Page: q.Page, PageSize: q.PageSize}, err
}

func CurrentUserStorageFiles(ctx context.Context, q model.Query, projectID string) (StorageFilePage, error) {
	user, ok := UserFromContext(ctx)
	if !ok || user.ID == "" {
		return StorageFilePage{}, errors.New("请先登录")
	}
	projectID = strings.TrimSpace(projectID)
	if projectID != "" {
		if err := repository.RequireStorageProjects(ctx, user.ID, []string{projectID}); err != nil {
			return StorageFilePage{}, err
		}
	} else {
		switch q.Category {
		case "canvas", "assets", "images", "videos", "showcase", "other", "orphans":
		default:
			return StorageFilePage{}, errors.New("存储分类无效")
		}
	}
	q.Normalize()
	return storageFilePage(ctx, user.ID, repository.StorageFileQuery{Query: q, ProjectID: projectID})
}

func CurrentUserStorageDeletePreview(ctx context.Context, ids []string, q model.Query) (StorageFilePage, error) {
	user, ok := UserFromContext(ctx)
	if !ok || user.ID == "" {
		return StorageFilePage{}, errors.New("请先登录")
	}
	ids = uniqueTrimmedStorageIDs(ids)
	if len(ids) == 0 || len(ids) > model.MaxPageSize {
		return StorageFilePage{}, errors.New("画布项目参数无效")
	}
	if err := repository.RequireStorageProjects(ctx, user.ID, ids); err != nil {
		return StorageFilePage{}, err
	}
	q.Normalize()
	return storageFilePage(ctx, user.ID, repository.StorageFileQuery{Query: q, DeleteIDs: ids})
}

func storageFilePage(ctx context.Context, userID string, q repository.StorageFileQuery) (StorageFilePage, error) {
	rows, total, err := repository.ReadStorageFiles(ctx, userID, q)
	items := make([]StorageFileItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, storageFileItem(row.StorageObject, row.RefType, row.RefID))
	}
	return StorageFilePage{Items: items, Total: total.ObjectCount, Bytes: total.UsedBytes,
		ObjectCount: total.ObjectCount, Page: q.Page, PageSize: q.PageSize}, err
}
