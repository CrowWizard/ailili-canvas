package repository

import (
	"strings"

	"github.com/CrowWizard/canvas/model"
)

// StorageObjectsForAccess loads only the identity and ACL columns for a batch.
func StorageObjectsForAccess(ids []string) (map[string]model.StorageObject, error) {
	objects := make(map[string]model.StorageObject, len(ids))
	if len(ids) == 0 {
		return objects, nil
	}
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var rows []model.StorageObject
	if err := db.Select("id", "object_key", "created_by").Where("id IN ? AND (deleted_at = '' OR deleted_at IS NULL)", ids).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, object := range rows {
		objects[object.ID] = object
	}
	return objects, nil
}

// StorageObjectsPublishedInCatalog resolves all candidate grants in one query.
// Only administrator-managed assets grant read access, just as in the single-file path.
func StorageObjectsPublishedInCatalog(identities map[string][]string) (map[string]bool, error) {
	published := make(map[string]bool)
	byURL := make(map[string][]string)
	for id, urls := range identities {
		for _, value := range urls {
			if value != "" {
				byURL[value] = append(byURL[value], id)
			}
		}
	}
	if len(byURL) == 0 {
		return published, nil
	}
	values := make([]string, 0, len(byURL))
	for value := range byURL {
		values = append(values, value)
	}
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var assets []struct {
		URL      string
		CoverURL string
	}
	if err := db.Model(&model.Asset{}).Select("url, cover_url").
		Where("split_part(url, ?, 1) IN ? OR split_part(cover_url, ?, 1) IN ?", "?", values, "?", values).
		Find(&assets).Error; err != nil {
		return nil, err
	}
	for _, asset := range assets {
		for _, value := range []string{asset.URL, asset.CoverURL} {
			stable, _, _ := strings.Cut(value, "?")
			for _, id := range byURL[stable] {
				published[id] = true
			}
		}
	}
	return published, nil
}
