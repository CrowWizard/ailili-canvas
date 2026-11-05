package repository

import (
	"context"
	"errors"

	"github.com/CrowWizard/canvas/model"
	"gorm.io/gorm"
)

type StorageTotal struct {
	UsedBytes   int64 `json:"usedBytes"`
	ObjectCount int64 `json:"objectCount"`
}

type StorageCategory struct {
	Category    string `json:"category"`
	Bytes       int64  `json:"bytes"`
	ObjectCount int64  `json:"objectCount"`
}

type StorageProject struct {
	ID              string `json:"id"`
	Title           string `json:"title"`
	ReferencedBytes int64  `json:"referencedBytes"`
	ExclusiveBytes  int64  `json:"exclusiveBytes"`
	ObjectCount     int64  `json:"objectCount"`
}

type StorageFileRow struct {
	model.StorageObject
	RefType string
	RefID   string
}

// 分类与项目归属在数据库计算，历史任务引用仅归类，不能视为删除项目后可释放。
const storageUsageCTE = `WITH owned AS (
 SELECT id, bytes, created_by FROM storage_objects WHERE created_by = ?
), refs AS (
 SELECT r.*, COALESCE(CASE
 WHEN r.ref_type = 'project' THEN r.ref_id
 WHEN r.ref_type = 'canvas_image_task' THEN image.source_id
 WHEN r.ref_type = 'canvas_audio_task' THEN audio.source_id
 WHEN r.ref_type = 'image_operation' THEN operation.project_id
 WHEN r.ref_type = 'canvas_generation_attempt' THEN attempt.project_id
 WHEN r.ref_type = 'canvas_generation_output' THEN output_attempt.project_id END, '') AS project_id,
 r.ref_type IN ('project','canvas_image_task','canvas_audio_task','image_operation') AS removable
 FROM storage_object_refs r
 JOIN owned o ON o.id = r.object_id
 LEFT JOIN canvas_image_tasks image ON r.ref_type = 'canvas_image_task' AND image.id = r.ref_id AND image.user_id = r.user_id
 LEFT JOIN canvas_audio_tasks audio ON r.ref_type = 'canvas_audio_task' AND audio.id = r.ref_id AND audio.user_id = r.user_id
 LEFT JOIN image_operations operation ON r.ref_type = 'image_operation' AND operation.id = r.ref_id AND operation.user_id = r.user_id
 LEFT JOIN canvas_generation_attempts attempt ON r.ref_type = 'canvas_generation_attempt' AND attempt.id = r.ref_id AND attempt.user_id = r.user_id
 LEFT JOIN canvas_generation_outputs output ON r.ref_type = 'canvas_generation_output' AND output.id = r.ref_id
 LEFT JOIN canvas_generation_attempts output_attempt ON output_attempt.id = output.attempt_id AND output_attempt.user_id = r.user_id
), classified AS (
 SELECT o.*, CASE
 WHEN EXISTS (SELECT 1 FROM refs r WHERE r.object_id=o.id AND r.user_id=o.created_by AND
 r.ref_type IN ('project','canvas_image_task','canvas_audio_task','image_operation','canvas_generation_attempt','canvas_generation_output')) THEN 'canvas'
 WHEN EXISTS (SELECT 1 FROM refs r WHERE r.object_id=o.id AND r.user_id=o.created_by AND r.ref_type='asset') THEN 'assets'
 WHEN EXISTS (SELECT 1 FROM refs r WHERE r.object_id=o.id AND r.user_id=o.created_by AND r.ref_type='image_log') THEN 'images'
 WHEN EXISTS (SELECT 1 FROM refs r WHERE r.object_id=o.id AND r.user_id=o.created_by AND r.ref_type='video_log') THEN 'videos'
 WHEN EXISTS (SELECT 1 FROM refs r WHERE r.object_id=o.id AND r.ref_type='showcase') THEN 'showcase'
 WHEN EXISTS (SELECT 1 FROM refs r WHERE r.object_id=o.id) THEN 'other'
 ELSE 'orphans' END AS category FROM owned o
) `

func ReadStorageTotal(ctx context.Context, userID string) (StorageTotal, error) {
	db, err := DBContext(ctx)
	var total StorageTotal
	if err != nil {
		return total, err
	}
	err = db.Model(&model.StorageObject{}).Where("created_by = ?", userID).
		Select("COALESCE(SUM(bytes),0) AS used_bytes, COUNT(*) AS object_count").Scan(&total).Error
	return total, err
}

func ReadStorageCategories(ctx context.Context, userID string) ([]StorageCategory, error) {
	db, err := DBContext(ctx)
	items := []StorageCategory{}
	if err != nil {
		return nil, err
	}
	err = db.Raw(storageUsageCTE+`SELECT category, SUM(bytes) AS bytes, COUNT(*) AS object_count
 FROM classified GROUP BY category ORDER BY category`, userID).Scan(&items).Error
	return items, err
}

type StorageFileQuery struct {
	model.Query
	ProjectID string
	DeleteIDs []string
}

func storageFileFilter(userID string, q StorageFileQuery) (string, []any) {
	args := []any{userID}
	if len(q.DeleteIDs) > 0 {
		return `EXISTS (SELECT 1 FROM refs r WHERE r.object_id=o.id AND r.user_id=o.created_by AND r.project_id IN ?)
 AND NOT EXISTS (SELECT 1 FROM refs r WHERE r.object_id=o.id AND
 (r.user_id<>o.created_by OR NOT r.removable OR r.project_id NOT IN ? OR r.project_id=''))`,
			append(args, q.DeleteIDs, q.DeleteIDs)
	}
	if q.ProjectID != "" {
		return `EXISTS (SELECT 1 FROM refs r WHERE r.object_id=o.id AND r.user_id=o.created_by AND r.project_id=?)`,
			append(args, q.ProjectID)
	}
	return "o.category = ?", append(args, q.Category)
}

func ReadStorageFiles(ctx context.Context, userID string, q StorageFileQuery) ([]StorageFileRow, StorageTotal, error) {
	db, err := DBContext(ctx)
	if err != nil {
		return nil, StorageTotal{}, err
	}
	return readStorageFiles(db, userID, q)
}

func readStorageFiles(db *gorm.DB, userID string, q StorageFileQuery) ([]StorageFileRow, StorageTotal, error) {
	filter, args := storageFileFilter(userID, q)
	items := []StorageFileRow{}
	var total StorageTotal
	err := db.Raw(storageUsageCTE+`SELECT COALESCE(SUM(o.bytes),0) AS used_bytes, COUNT(*) AS object_count
 FROM classified o WHERE `+filter, args...).Scan(&total).Error
	if err != nil {
		return nil, total, err
	}
	// 只为当前页读取来源正文，原始 JSON 不参与汇总。
	query := storageUsageCTE + `SELECT file.*, COALESCE(link.ref_type,'') AS ref_type, COALESCE(link.ref_id,'') AS ref_id
 FROM classified o JOIN storage_objects file ON file.id=o.id LEFT JOIN LATERAL (
 SELECT CASE WHEN r.project_id<>'' THEN 'project' ELSE r.ref_type END AS ref_type,
 CASE WHEN r.project_id<>'' THEN r.project_id ELSE r.ref_id END AS ref_id
 FROM refs r WHERE r.object_id=o.id AND r.user_id=o.created_by
 ORDER BY CASE WHEN r.project_id<>'' THEN 0 ELSE 1 END, r.ref_type, r.ref_id LIMIT 1
 ) link ON true WHERE ` + filter + ` ORDER BY o.bytes DESC, o.id LIMIT ? OFFSET ?`
	err = db.Raw(query, append(args, q.PageSize, q.Offset())...).Scan(&items).Error
	return items, total, err
}

func RequireStorageProjects(ctx context.Context, userID string, ids []string) error {
	db, err := DBContext(ctx)
	if err != nil {
		return err
	}
	var count int64
	err = db.Model(&model.CanvasProject{}).Where("user_id=? AND id IN ? AND deleted_at=''", userID, ids).Count(&count).Error
	if err != nil {
		return err
	}
	if count != int64(len(ids)) {
		return errors.New("画布不存在或无权访问")
	}
	return nil
}

func ReadStorageProjects(ctx context.Context, userID string, q model.Query) ([]StorageProject, int64, error) {
	db, err := DBContext(ctx)
	if err != nil {
		return nil, 0, err
	}
	return readStorageProjects(db, userID, q)
}

func readStorageProjects(db *gorm.DB, userID string, q model.Query) ([]StorageProject, int64, error) {
	const projectCTE = `, project_files AS (
 SELECT DISTINCT p.id, p.title, o.id AS object_id, o.bytes,
 NOT EXISTS (SELECT 1 FROM refs other WHERE other.object_id=o.id AND
 (other.user_id<>p.user_id OR NOT other.removable OR other.project_id<>p.id)) AS exclusive
 FROM canvas_projects p JOIN refs r ON r.user_id=p.user_id AND r.project_id=p.id
 JOIN owned o ON o.id=r.object_id WHERE p.user_id=? AND p.deleted_at=''
), project_usage AS (
 SELECT id,title,SUM(bytes) AS referenced_bytes, SUM(CASE WHEN exclusive THEN bytes ELSE 0 END) AS exclusive_bytes,
 COUNT(*) AS object_count FROM project_files GROUP BY id,title
) `
	var total int64
	items := []StorageProject{}
	err := db.Raw(storageUsageCTE+projectCTE+`SELECT COUNT(*) FROM project_usage`, userID, userID).Scan(&total).Error
	if err != nil {
		return nil, 0, err
	}
	err = db.Raw(storageUsageCTE+projectCTE+`SELECT * FROM project_usage ORDER BY referenced_bytes DESC,id LIMIT ? OFFSET ?`,
		userID, userID, q.PageSize, q.Offset()).Scan(&items).Error
	return items, total, err
}
