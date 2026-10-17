package repository

import (
	"strings"

	"github.com/CrowWizard/canvas/model"
)

// StorageObjectPublishedInCatalog consults only the administrator-managed catalog.
// User projects, user asset JSON and storage_refs are deliberately not grants.
func StorageObjectPublishedInCatalog(urls []string) (bool, error) {
	db, err := DB()
	if err != nil {
		return false, err
	}
	query := db.Model(&model.Asset{}).Where("1 = 0")
	for _, value := range urls {
		if value == "" {
			continue
		}
		// Split ticket/query suffixes without SQL LIKE wildcard interpretation.
		query = query.Or("split_part(url, ?, 1) = ? OR split_part(cover_url, ?, 1) = ?", "?", value, "?", value)
	}
	var count int64
	err = query.Count(&count).Error
	return count > 0, err
}

func GetStorageObjectByKey(key string) (model.StorageObject, error) {
	db, err := DB()
	if err != nil {
		return model.StorageObject{}, err
	}
	var object model.StorageObject
	err = db.Where("provider_id = ? AND object_key = ?", "server-s3", strings.TrimLeft(key, "/")).First(&object).Error
	return object, err
}
