package repository

import (
	"context"
	"strings"

	"github.com/CrowWizard/canvas/model"
	"gorm.io/gorm"
)

func ReplaceStorageObjectRefs(ctx context.Context, userID, refType, refID string, objectIDs []string) error {
	userID = strings.TrimSpace(userID)
	refType = strings.TrimSpace(refType)
	refID = strings.TrimSpace(refID)
	if userID == "" || refType == "" || refID == "" {
		return nil
	}
	objectIDs, err := existingStorageObjectIDs(ctx, objectIDs)
	if err != nil {
		return err
	}
	db, err := DBContext(ctx)
	if err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ? AND ref_type = ? AND ref_id = ?", userID, refType, refID).Delete(&model.StorageObjectRef{}).Error; err != nil {
			return err
		}
		if len(objectIDs) == 0 {
			return nil
		}
		refs := make([]model.StorageObjectRef, 0, len(objectIDs))
		for _, objectID := range objectIDs {
			refs = append(refs, model.StorageObjectRef{ObjectID: objectID, RefType: refType, RefID: refID, UserID: userID})
		}
		return tx.Create(&refs).Error
	})
}

func ReplaceStorageObjectRefsByType(ctx context.Context, userID, refType string, refs []model.StorageObjectRef) error {
	userID = strings.TrimSpace(userID)
	refType = strings.TrimSpace(refType)
	if userID == "" || refType == "" {
		return nil
	}
	ids := make([]string, 0, len(refs))
	for _, ref := range refs {
		ids = append(ids, ref.ObjectID)
	}
	existing, err := existingStorageObjectIDs(ctx, ids)
	if err != nil {
		return err
	}
	allowed := map[string]struct{}{}
	for _, id := range existing {
		allowed[id] = struct{}{}
	}
	filtered := make([]model.StorageObjectRef, 0, len(refs))
	seen := map[string]struct{}{}
	for _, ref := range refs {
		if _, ok := allowed[ref.ObjectID]; !ok {
			continue
		}
		key := ref.ObjectID + "\x00" + ref.RefID
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		filtered = append(filtered, model.StorageObjectRef{ObjectID: ref.ObjectID, RefType: refType, RefID: ref.RefID, UserID: userID})
	}
	db, err := DBContext(ctx)
	if err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ? AND ref_type = ?", userID, refType).Delete(&model.StorageObjectRef{}).Error; err != nil {
			return err
		}
		if len(filtered) == 0 {
			return nil
		}
		return tx.Create(&filtered).Error
	})
}

func ReplaceAllStorageObjectRefs(refs []model.StorageObjectRef) error {
	ids := make([]string, 0, len(refs))
	for _, ref := range refs {
		ids = append(ids, ref.ObjectID)
	}
	existing, err := existingStorageObjectIDs(context.Background(), ids)
	if err != nil {
		return err
	}
	allowed := map[string]struct{}{}
	for _, id := range existing {
		allowed[id] = struct{}{}
	}
	filtered := make([]model.StorageObjectRef, 0, len(refs))
	seen := map[string]struct{}{}
	for _, ref := range refs {
		if _, ok := allowed[ref.ObjectID]; !ok {
			continue
		}
		key := ref.UserID + "\x00" + ref.RefType + "\x00" + ref.RefID + "\x00" + ref.ObjectID
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		filtered = append(filtered, ref)
	}
	db, err := DB()
	if err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("1 = 1").Delete(&model.StorageObjectRef{}).Error; err != nil {
			return err
		}
		if len(filtered) == 0 {
			return nil
		}
		return tx.CreateInBatches(filtered, 200).Error
	})
}

func ListStorageObjectRefsByUser(userID string) ([]model.StorageObjectRef, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var refs []model.StorageObjectRef
	err = db.Where("user_id = ?", strings.TrimSpace(userID)).Find(&refs).Error
	return refs, err
}

func SumStorageBytesByCreator(userID string) (int64, int64, error) {
	db, err := DB()
	if err != nil {
		return 0, 0, err
	}
	var result struct {
		Bytes int64
		Count int64
	}
	err = db.Model(&model.StorageObject{}).
		Select("COALESCE(SUM(bytes), 0) AS bytes, COUNT(*) AS count").
		Where("created_by = ?", strings.TrimSpace(userID)).
		Scan(&result).Error
	return result.Bytes, result.Count, err
}

func ListStorageObjectsByCreator(userID string) ([]model.StorageObject, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var objects []model.StorageObject
	err = db.Select("id", "bytes", "created_by", "public_url", "mime_type").Where("created_by = ?", strings.TrimSpace(userID)).Find(&objects).Error
	return objects, err
}

func ListUnreferencedStorageObjectIDs(userID string) ([]string, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var ids []string
	err = db.Model(&model.StorageObject{}).
		Select("storage_objects.id").
		Joins("LEFT JOIN storage_object_refs ON storage_object_refs.object_id = storage_objects.id").
		Where("storage_objects.created_by = ? AND storage_object_refs.object_id IS NULL", strings.TrimSpace(userID)).
		Pluck("storage_objects.id", &ids).Error
	return ids, err
}

func CountStorageObjectRefsByIDs(objectIDs []string) (map[string]int64, error) {
	result := map[string]int64{}
	if len(objectIDs) == 0 {
		return result, nil
	}
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var rows []struct {
		ObjectID string
		Count    int64
	}
	err = db.Model(&model.StorageObjectRef{}).
		Select("object_id, COUNT(*) AS count").
		Where("object_id IN ?", objectIDs).
		Group("object_id").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.ObjectID] = row.Count
	}
	return result, nil
}

func ListLiveCanvasProjectsForStorageRefs() ([]model.CanvasProject, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var projects []model.CanvasProject
	err = db.Select("user_id", "id", "title", "workspace_data", "metadata_data", "metadata_revision", "workspace_revision", "created_at", "updated_at").Where("deleted_at = ''").Find(&projects).Error
	return projects, err
}

func ListUserCanvasProjectsIncludingDeleted(userID string) ([]model.CanvasProject, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var projects []model.CanvasProject
	err = db.Select("user_id", "id", "title", "workspace_data", "metadata_data", "metadata_revision", "workspace_revision", "created_at", "updated_at", "deleted_at").Where("user_id = ?", strings.TrimSpace(userID)).Order("deleted_at ASC, updated_at DESC").Find(&projects).Error
	return projects, err
}

func ListUserConfigsForStorageRefs() ([]model.UserConfig, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var configs []model.UserConfig
	err = db.Select("user_id", "asset_data", "image_history").Find(&configs).Error
	return configs, err
}

func ListLiveImageGenerationLogsForStorageRefs() ([]model.ImageGenerationLog, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var logs []model.ImageGenerationLog
	err = db.Select("user_id", "id", "payload_json").Where("deleted_at = ''").Find(&logs).Error
	return logs, err
}

func ListLiveVideoGenerationLogsForStorageRefs() ([]model.VideoGenerationLog, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var logs []model.VideoGenerationLog
	err = db.Select("user_id", "id", "payload_json").Where("deleted_at = ''").Find(&logs).Error
	return logs, err
}

func ListCanvasImageTasksForStorageRefs() ([]model.CanvasImageTask, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var tasks []model.CanvasImageTask
	err = db.Select("id", "user_id", "source_id", "storage_key", "image_url", "image_urls").Find(&tasks).Error
	return tasks, err
}

func ListCanvasAudioTasksForStorageRefs() ([]model.CanvasAudioTask, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var tasks []model.CanvasAudioTask
	err = db.Select("id", "user_id", "source_id", "storage_key", "subtitle_storage_key", "download_storage_key").Where("storage_key <> '' OR subtitle_storage_key <> '' OR download_storage_key <> ''").Find(&tasks).Error
	return tasks, err
}

func ListUserCanvasImageTasksBySource(userID, sourceID string, nodeIDs []string) ([]model.CanvasImageTask, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var tasks []model.CanvasImageTask
	query := db.Select("id", "user_id", "source_id", "storage_key").Where("user_id = ? AND source = ? AND source_id = ?", userID, "canvas", sourceID)
	if len(nodeIDs) > 0 {
		query = query.Where("node_id IN ?", nodeIDs)
	}
	err = query.Find(&tasks).Error
	return tasks, err
}

func ListUserCanvasAudioTasksBySource(userID, sourceID string, nodeIDs []string) ([]model.CanvasAudioTask, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var tasks []model.CanvasAudioTask
	query := db.Select("id", "user_id", "source_id", "storage_key", "subtitle_storage_key", "download_storage_key").Where("user_id = ? AND source = ? AND source_id = ?", userID, "canvas", sourceID)
	if len(nodeIDs) > 0 {
		query = query.Where("node_id IN ?", nodeIDs)
	}
	err = query.Find(&tasks).Error
	return tasks, err
}

func ListUserCanvasTaskSources(userID string) ([]model.CanvasImageTask, []model.CanvasAudioTask, error) {
	db, err := DB()
	if err != nil {
		return nil, nil, err
	}
	var images []model.CanvasImageTask
	if err := db.Select("id", "source_id").Where("user_id = ?", userID).Find(&images).Error; err != nil {
		return nil, nil, err
	}
	var audios []model.CanvasAudioTask
	if err := db.Select("id", "source_id").Where("user_id = ?", userID).Find(&audios).Error; err != nil {
		return nil, nil, err
	}
	return images, audios, nil
}

func existingStorageObjectIDs(ctx context.Context, ids []string) ([]string, error) {
	unique := uniqueTrimmedValues(ids...)
	if len(unique) == 0 {
		return nil, nil
	}
	db, err := DBContext(ctx)
	if err != nil {
		return nil, err
	}
	var existing []string
	err = db.Model(&model.StorageObject{}).Where("id IN ?", unique).Pluck("id", &existing).Error
	return existing, err
}
