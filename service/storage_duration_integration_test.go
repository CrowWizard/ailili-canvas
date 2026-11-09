package service

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/CrowWizard/canvas/config"
	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func TestStorageDurationStoredLifecycle(t *testing.T) {
	dsn := os.Getenv("BILLING_TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("BILLING_TEST_DATABASE_DSN is required")
	}
	if os.Getenv("CANVAS_DURATION_TEST_CHILD") != "1" {
		command := exec.Command(os.Args[0], "-test.run=^TestStorageDurationStoredLifecycle$", "-test.v")
		command.Env = append(os.Environ(), "CANVAS_DURATION_TEST_CHILD=1")
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("duration lifecycle subprocess: %v\n%s", err, output)
		}
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	connection, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close(context.Background())
	schema := "duration_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	quoted := pgx.Identifier{schema}.Sanitize()
	if _, err := connection.Exec(ctx, "CREATE SCHEMA "+quoted); err != nil {
		t.Fatal(err)
	}
	defer connection.Exec(context.Background(), "DROP SCHEMA "+quoted+" CASCADE")
	if parsed, err := url.Parse(dsn); err == nil && (parsed.Scheme == "postgres" || parsed.Scheme == "postgresql") {
		query := parsed.Query()
		query.Set("search_path", schema)
		parsed.RawQuery = query.Encode()
		dsn = parsed.String()
	} else {
		dsn += " search_path=" + schema
	}
	isolated, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	var database, actualSchema string
	err = isolated.QueryRow(ctx, "SELECT current_database(), current_schema()").Scan(&database, &actualSchema)
	isolated.Close(ctx)
	if err != nil || database != "canvas_relational_test" || actualSchema != schema {
		t.Fatalf("refusing database %s/%s: %v", database, actualSchema, err)
	}
	var files sync.Map
	var reads atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut {
			data, _ := io.ReadAll(r.Body)
			files.Store(r.URL.Path, data)
			return
		}
		if r.Method == http.MethodGet {
			reads.Add(1)
			if data, ok := files.Load(r.URL.Path); ok {
				_, _ = w.Write(data.([]byte))
				return
			}
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()
	config.Cfg = config.Config{StorageDriver: "postgres", DatabaseDSN: dsn, DatabaseSlowQueryThresholdMS: 200,
		AILogDir: filepath.Join(t.TempDir(), "logs", "ai-calls"), StorageProvider: "s3",
		StorageEndpoint: server.URL, StorageBucket: "duration-fixtures", StorageAccessKey: "fixture-access",
		StorageSecretKey: "fixture-secret", StoragePathStyle: true}
	db, err := repository.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	defer sqlDB.Close()
	owner := model.User{ID: "owner", Username: "owner", AffCode: "owner", Role: model.UserRoleUser, Status: model.UserStatusActive}
	if err := db.Create(&owner).Error; err != nil {
		t.Fatal(err)
	}
	ctx = WithUser(ctx, model.PublicUser(owner))
	data, err := exec.Command("ffmpeg", "-nostdin", "-v", "error", "-f", "lavfi", "-i",
		"anullsrc=r=16000:cl=mono", "-t", "2", "-c:a", "pcm_s16le", "-f", "wav", "pipe:1").Output()
	if err != nil {
		t.Fatal(err)
	}
	upload, err := UploadStorageObject(ctx, "fixture.wav", "audio/wav", data)
	if err != nil || upload.DurationMs != 0 {
		t.Fatalf("upload should complete before duration probing: %+v %v", upload, err)
	}
	stop, err := StartStorageDurationWorkers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		current, err := repository.GetStorageObject(upload.ID)
		if err != nil {
			t.Fatal(err)
		}
		if current.DurationMs > 0 {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("background worker did not persist duration")
		case <-ticker.C:
		}
	}
	object, err := ReadableStorageObject(ctx, upload.ID)
	if err != nil {
		t.Fatal(err)
	}
	seconds, err := storedMediaDuration(ctx, object)
	if err != nil || seconds != 2 {
		t.Fatalf("uploaded duration=%v err=%v", seconds, err)
	}
	object, err = ReadableStorageObject(ctx, upload.ID)
	if err != nil || object.DurationMs != 2000 || object.DurationSource != "probe" {
		t.Fatalf("probe was not persisted: %+v %v", object, err)
	}
	before := reads.Load()
	for range 2 {
		if seconds, err := storedMediaDuration(ctx, object); err != nil || seconds != 2 {
			t.Fatalf("cached duration=%v err=%v", seconds, err)
		}
	}
	if reads.Load() != before {
		t.Fatal("cache hit downloaded media again")
	}
	stop()
	old := model.StorageObject{ID: "old-generated", ObjectKey: "old.mp4", MimeType: "video/mp4", Bytes: 100, CreatedBy: owner.ID}
	if err := db.Create(&old).Error; err != nil {
		t.Fatal(err)
	}
	task := model.VideoTask{ID: "old-task", UserID: owner.ID, StorageKey: "server:" + old.ID,
		Status: "completed", RequestBody: `{"seconds":6}`, Seconds: "6.4"}
	if err := db.Create(&task).Error; err != nil {
		t.Fatal(err)
	}
	if seconds, err := storedMediaDuration(ctx, old); err != nil || seconds != 6 || reads.Load() != before {
		t.Fatalf("old generation did not use request: seconds=%v reads=%v err=%v", seconds, reads.Load(), err)
	}
	generated, err := UploadStorageObject(withRequestedMediaDuration(ctx, []byte(`{"seconds":6}`), "application/json"),
		"generated.wav", "audio/wav", data)
	if err != nil || generated.DurationMs != 6000 {
		t.Fatalf("generated request duration lost: %+v %v", generated, err)
	}
	var jobs int64
	if err := db.Model(&model.StorageDurationJob{}).Where("object_id = ?", generated.ID).Count(&jobs).Error; err != nil || jobs != 0 {
		t.Fatalf("known duration should not enqueue probing: jobs=%v err=%v", jobs, err)
	}
	if _, err := ReadableStorageObject(context.Background(), generated.ID); err == nil {
		t.Fatal("cached duration bypassed authentication")
	}
	rule := videoTestRule(t, "wan3.0-openai")
	if role, facts, err := inspectVideoReference(ctx, &rule,
		videoReference{Role: "reference_audio", Value: generated.StorageKey}); err != nil || role != "reference_audio" || facts.Seconds != 6 || reads.Load() != before {
		t.Fatalf("reference validation did not reuse cache: %s %+v reads=%d err=%v", role, facts, reads.Load(), err)
	}
	if _, _, err := inspectVideoReference(context.Background(), &rule,
		videoReference{Role: "reference_audio", Value: generated.StorageKey}); err == nil {
		t.Fatal("reference cache bypassed authentication")
	}
}
