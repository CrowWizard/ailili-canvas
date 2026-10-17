package service

import (
	"context"
	"time"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
)

func ListAssets(ctx context.Context, q model.Query) (model.AssetList, error) {
	items, total, err := repository.ListAssets(q)
	if err != nil {
		return model.AssetList{}, err
	}
	for index := range items {
		if err := normalizeAssetMedia(ctx, &items[index]); err != nil { return model.AssetList{}, err }
	}
	tags, err := repository.ListAssetTags(q)
	if err != nil {
		return model.AssetList{}, err
	}
	return model.AssetList{Items: items, Tags: tags, Total: int(total)}, nil
}

func SaveAsset(ctx context.Context, item model.Asset) (model.Asset, error) {
	now := time.Now().Format(time.RFC3339)
	if item.Type == "" {
		item.Type = model.AssetTypeText
	}
	if item.ID == "" {
		item.ID = newID("asset")
		item.CreatedAt = now
	}
	item.UpdatedAt = now
	if item.CoverURL == "" {
		item.CoverURL = assetCoverURL(item)
	}
	if err := normalizeAssetMedia(ctx, &item); err != nil { return model.Asset{}, err }
	return repository.SaveAsset(item)
}

func normalizeAssetMedia(ctx context.Context, item *model.Asset) error {
	original := item.URL
	var err error
	item.URL, err = NormalizeStorageMediaURL(ctx, item.URL)
	if err != nil { return err }
	if item.CoverURL == original {
		item.CoverURL = item.URL
		return nil
	}
	item.CoverURL, err = NormalizeStorageMediaURL(ctx, item.CoverURL)
	return err
}

func DeleteAsset(id string) error {
	return repository.DeleteAsset(id)
}

func assetCoverURL(item model.Asset) string {
	if item.CoverURL != "" {
		return item.CoverURL
	}
	if item.Type == model.AssetTypeImage {
		return item.URL
	}
	return ""
}
