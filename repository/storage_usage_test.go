package repository

import (
	"testing"

	"github.com/CrowWizard/canvas/model"
	"gorm.io/gorm"
)

func storageUsageTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := billingTestDB(t)
	if err := db.AutoMigrate(&model.StorageObject{}, &model.StorageObjectRef{}, &model.CanvasProject{},
		&model.CanvasImageTask{}, &model.CanvasAudioTask{}, &model.ImageOperation{},
		&model.CanvasGenerationAttempt{}, &model.CanvasGenerationOutput{}); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestStorageUsagePagesAndCollectiveRelease(t *testing.T) {
	db := storageUsageTestDB(t)
	objects := []model.StorageObject{}
	for i, id := range []string{"shared", "exclusive", "asset", "history", "orphan", "showcase", "foreign-ref"} {
		objects = append(objects, model.StorageObject{ID: id, ObjectKey: id, CreatedBy: "owner", Bytes: int64(i+1) * 10,
			Prompt: "stored prompt", OriginJSON: `{"width":123}`, SourceTitle: "stored source"})
	}
	objects = append(objects, model.StorageObject{ID: "foreign", ObjectKey: "foreign", CreatedBy: "other", Bytes: 9999})
	projects := []model.CanvasProject{{UserID: "owner", ID: "a", Title: "A"}, {UserID: "owner", ID: "b", Title: "B"},
		{UserID: "other", ID: "foreign"}}
	refs := []model.StorageObjectRef{
		{UserID: "owner", ObjectID: "shared", RefType: "project", RefID: "a"},
		{UserID: "owner", ObjectID: "shared", RefType: "project", RefID: "b"},
		{UserID: "owner", ObjectID: "exclusive", RefType: "project", RefID: "a"},
		{UserID: "owner", ObjectID: "asset", RefType: "project", RefID: "a"},
		{UserID: "owner", ObjectID: "asset", RefType: "asset", RefID: "asset-1"},
		{UserID: "owner", ObjectID: "history", RefType: "canvas_generation_output", RefID: "output"},
		{UserID: "owner", ObjectID: "history", RefType: "canvas_generation_attempt", RefID: "attempt"},
		{UserID: "owner", ObjectID: "showcase", RefType: "showcase", RefID: "work"},
		{UserID: "other", ObjectID: "foreign-ref", RefType: "asset", RefID: "foreign-asset"},
	}
	for _, value := range []any{&objects, &projects, &refs,
		&model.CanvasGenerationAttempt{ID: "attempt", UserID: "owner", ProjectID: "a"},
		&model.CanvasGenerationOutput{ID: "output", AttemptID: "attempt", StorageObjectID: "history"}} {
		if err := db.Create(value).Error; err != nil {
			t.Fatal(err)
		}
	}
	q := model.Query{Page: 1, PageSize: 1, Category: "canvas"}
	items, total, err := readStorageFiles(db, "owner", StorageFileQuery{Query: q})
	if err != nil {
		t.Fatal(err)
	}
	if total.ObjectCount != 4 || total.UsedBytes != 100 || len(items) != 1 || items[0].ID != "history" {
		t.Fatalf("incorrect deduplicated canvas page: %+v %+v", items, total)
	}
	if items[0].Prompt != "stored prompt" || items[0].OriginJSON != `{"width":123}` || items[0].RefID != "a" {
		t.Fatalf("stored origin fields missing: %+v", items[0])
	}
	q.Page = 2
	items, _, err = readStorageFiles(db, "owner", StorageFileQuery{Query: q})
	if err != nil || len(items) != 1 || items[0].ID != "asset" {
		t.Fatalf("wrong second page: %+v %v", items, err)
	}
	q.Page, q.PageSize = 1, 20
	_, total, err = readStorageFiles(db, "owner", StorageFileQuery{Query: q, DeleteIDs: []string{"a"}})
	if err != nil || total.UsedBytes != 20 {
		t.Fatalf("single release counted shared/retained files: %+v %v", total, err)
	}
	_, total, err = readStorageFiles(db, "owner", StorageFileQuery{Query: q, DeleteIDs: []string{"a", "b"}})
	if err != nil || total.UsedBytes != 30 || total.ObjectCount != 2 {
		t.Fatalf("collective release incorrect: %+v %v", total, err)
	}
	q.Category = "orphans"
	items, total, err = readStorageFiles(db, "owner", StorageFileQuery{Query: q})
	if err != nil || total.ObjectCount != 1 || len(items) != 1 || items[0].ID != "orphan" {
		t.Fatalf("foreign references were treated as orphan: %+v %+v %v", items, total, err)
	}
	rows, count, err := readStorageProjects(db, "owner", q)
	if err != nil || count != 2 || len(rows) != 2 || rows[0].ID != "a" || rows[0].ReferencedBytes != 100 || rows[0].ExclusiveBytes != 20 {
		t.Fatalf("project usage doubled refs or leaked another account: %+v %d %v", rows, count, err)
	}
	var categories []StorageCategory
	if err := db.Raw(storageUsageCTE+`SELECT category, SUM(bytes) AS bytes, COUNT(*) AS object_count FROM classified GROUP BY category`, "owner").Scan(&categories).Error; err != nil {
		t.Fatal(err)
	}
	var sum int64
	for _, category := range categories {
		sum += category.Bytes
	}
	if sum != 280 {
		t.Fatalf("categories do not sum to total: %+v", categories)
	}
}

func TestStorageUsageClassifiesLegacyTasksAndHistory(t *testing.T) {
	db := storageUsageTestDB(t)
	objects := []model.StorageObject{}
	refs := []model.StorageObjectRef{}
	types := map[string]string{"assets": "asset", "images": "image_log", "videos": "video_log",
		"showcase": "showcase", "other": "unknown", "image": "canvas_image_task",
		"audio": "canvas_audio_task", "operation": "image_operation", "history": "canvas_generation_attempt"}
	for id, kind := range types {
		objects = append(objects, model.StorageObject{ID: id, ObjectKey: id, CreatedBy: "owner", Bytes: 10})
		refs = append(refs, model.StorageObjectRef{ObjectID: id, UserID: "owner", RefType: kind, RefID: id})
	}
	for _, value := range []any{&objects, &refs, &model.CanvasProject{ID: "project", UserID: "owner"},
		&model.CanvasImageTask{ID: "image", UserID: "owner", SourceID: "project"},
		&model.CanvasAudioTask{ID: "audio", UserID: "owner", SourceID: "project"},
		&model.ImageOperation{ID: "operation", UserID: "owner", ProjectID: "project"},
		&model.CanvasGenerationAttempt{ID: "history", UserID: "owner", ProjectID: "project"}} {
		if err := db.Create(value).Error; err != nil {
			t.Fatal(err)
		}
	}
	q := model.Query{Page: 1, PageSize: 20}
	for _, category := range []string{"assets", "images", "videos", "showcase", "other"} {
		q.Category = category
		items, total, err := readStorageFiles(db, "owner", StorageFileQuery{Query: q})
		if err != nil || len(items) != 1 || items[0].ID != category || total.UsedBytes != 10 {
			t.Fatalf("wrong category %s: %+v %+v %v", category, items, total, err)
		}
	}
	_, total, err := readStorageFiles(db, "owner", StorageFileQuery{Query: q, ProjectID: "project"})
	if err != nil || total.ObjectCount != 4 || total.UsedBytes != 40 {
		t.Fatalf("legacy/history project mapping missing: %+v %v", total, err)
	}
	_, total, err = readStorageFiles(db, "owner", StorageFileQuery{Query: q, DeleteIDs: []string{"project"}})
	if err != nil || total.ObjectCount != 3 || total.UsedBytes != 30 {
		t.Fatalf("legacy release included retained history: %+v %v", total, err)
	}
}
