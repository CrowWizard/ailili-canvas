package service

import (
	"context"
	"encoding/binary"
	"errors"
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

func TestExtractStoredVideoAudioWAVRejectsInvalidSources(t *testing.T) {
	for _, key := range []string{"", "source", "server:", "https://private.invalid/source.mov", "blob:https://canvas.invalid/video", "server:https://private.invalid/source.mov", "server:../source", "server:source?ticket=secret"} {
		t.Run(key, func(t *testing.T) {
			data, duration, err := ExtractStoredVideoAudioWAV(context.Background(), key)
			if err == nil || errors.Is(err, ErrMediaAuthentication) || len(data) != 0 || duration != 0 {
				t.Fatalf("invalid source must fail before authentication or source access: data=%d duration=%d err=%v", len(data), duration, err)
			}
		})
	}
	if _, _, err := ExtractStoredVideoAudioWAV(context.Background(), "server:private"); !errors.Is(err, ErrMediaAuthentication) {
		t.Fatalf("anonymous extraction must fail before database/source access: %v", err)
	}
}

// Run the real repository ACL boundary in a subprocess: repository.DB is a
// process-global singleton and must never point other service tests at this schema.
func TestExtractStoredVideoAudioWAV(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("BILLING_TEST_DATABASE_DSN"))
	if dsn == "" {
		t.Skip("BILLING_TEST_DATABASE_DSN is required for stored audio consumer coverage")
	}
	if os.Getenv("CANVAS_AUDIO_STORAGE_TEST_CHILD") != "1" {
		command := exec.Command(os.Args[0], "-test.run=^TestExtractStoredVideoAudioWAV$", "-test.v")
		command.Env = append(os.Environ(), "CANVAS_AUDIO_STORAGE_TEST_CHILD=1")
		output, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("stored audio consumer subprocess: %v\n%s", err, output)
		}
		t.Logf("%s", output)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	connection, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = connection.Close(context.Background()) })
	var baseDatabase string
	if err := connection.QueryRow(ctx, "SELECT current_database()").Scan(&baseDatabase); err != nil {
		t.Fatal(err)
	}
	schema := "audio_storage_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	quotedSchema := pgx.Identifier{schema}.Sanitize()
	if _, err := connection.Exec(ctx, "CREATE SCHEMA "+quotedSchema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := connection.Exec(context.Background(), "DROP SCHEMA "+quotedSchema+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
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
	var actualDatabase, actualSchema string
	err = isolated.QueryRow(ctx, "SELECT current_database(), current_schema()").Scan(&actualDatabase, &actualSchema)
	_ = isolated.Close(ctx)
	if err != nil || actualDatabase != baseDatabase || actualSchema != schema {
		t.Fatalf("audio test database isolation failed: database=%s schema=%s err=%v", actualDatabase, actualSchema, err)
	}

	var reads atomic.Int32
	var files sync.Map
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reads.Add(1)
		if r.Method != http.MethodGet || !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 ") || r.URL.Query().Get("ticket") != "" || r.Header.Get("Range") != "" {
			t.Error("extraction must read the signed original object, not browser media or a range")
		}
		file, ok := files.Load(r.URL.Path)
		if !ok {
			http.Error(w, "private upstream diagnostics must not be returned", http.StatusForbidden)
			return
		}
		http.ServeFile(w, r, file.(string))
	}))
	defer source.Close()
	config.Cfg = config.Config{
		StorageDriver: "postgres", DatabaseDSN: dsn, DatabaseSlowQueryThresholdMS: 200,
		AILogDir:        filepath.Join(t.TempDir(), "logs", "ai-calls"),
		StorageProvider: "s3", StorageEndpoint: source.URL, StorageBucket: "private-audio",
		StorageAccessKey: "fixture-access", StorageSecretKey: "fixture-secret", StoragePathStyle: true,
	}
	db, err := repository.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	owner := model.User{ID: "owner", Username: "owner", AffCode: "owner", Role: model.UserRoleUser, Status: model.UserStatusActive}
	other := model.User{ID: "other", Username: "other", AffCode: "other", Role: model.UserRoleUser, Status: model.UserStatusActive}
	if err := db.Create(&[]model.User{owner, other}).Error; err != nil {
		t.Fatal(err)
	}
	object := model.StorageObject{ID: "source", ProviderID: "server-s3", Bucket: config.Cfg.StorageBucket, ObjectKey: "owner/original.mov", MimeType: "video/quicktime", Bytes: 1, CreatedBy: owner.ID}
	if err := db.Create(&object).Error; err != nil {
		t.Fatal(err)
	}
	ownerContext := WithUser(ctx, model.PublicUser(owner))
	otherContext := WithUser(ctx, model.AuthUser{ID: other.ID, Role: model.UserRoleAdmin})

	t.Run("unpublished_private_video_rejected_before_source_read", func(t *testing.T) {
		if _, _, err := ExtractStoredVideoAudioWAV(otherContext, "server:source"); !errors.Is(err, ErrMediaForbidden) {
			t.Fatalf("another user's unpublished private video was not denied: %v", err)
		}
		if reads.Load() != 0 {
			t.Fatalf("unauthorized consumer opened private source: reads=%d", reads.Load())
		}
	})
	t.Run("inactive_owner_rejected_before_source_read", func(t *testing.T) {
		if err := db.Model(&model.User{}).Where("id = ?", owner.ID).Update("status", model.UserStatusBan).Error; err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := db.Model(&model.User{}).Where("id = ?", owner.ID).Update("status", model.UserStatusActive).Error; err != nil {
				t.Error(err)
			}
		})
		if _, _, err := ExtractStoredVideoAudioWAV(ownerContext, "server:source"); !errors.Is(err, ErrMediaForbidden) || reads.Load() != 0 {
			t.Fatalf("inactive user's cached actor was accepted: reads=%d err=%v", reads.Load(), err)
		}
	})
	for _, item := range []struct {
		name   string
		change func(*model.StorageObject)
	}{
		{"direct", func(value *model.StorageObject) { value.Direct = true }},
		{"deleted", func(value *model.StorageObject) { value.DeletedAt = "2026-10-19T00:00:00Z" }},
		{"not_video", func(value *model.StorageObject) { value.MimeType = "image/png" }},
		{"wrong_provider", func(value *model.StorageObject) { value.ProviderID = "other-provider" }},
		{"wrong_bucket", func(value *model.StorageObject) { value.Bucket = "another-bucket" }},
		{"oversize", func(value *model.StorageObject) { value.Bytes = storageVideoMaxBytes*maxConcatVideos + 1 }},
	} {
		t.Run(item.name, func(t *testing.T) {
			changed := object
			item.change(&changed)
			if err := db.Save(&changed).Error; err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := db.Save(&object).Error; err != nil {
					t.Error(err)
				}
			})
			if _, _, err := ExtractStoredVideoAudioWAV(ownerContext, "server:source"); err == nil || reads.Load() != 0 {
				t.Fatalf("invalid stored source was read: reads=%d err=%v", reads.Load(), err)
			}
		})
	}
	t.Run("upstream_errors_are_sanitized", func(t *testing.T) {
		_, _, err := ExtractStoredVideoAudioWAV(ownerContext, "server:source")
		if err == nil || err.Error() != "视频读取失败" {
			t.Fatalf("private source error was exposed: %v", err)
		}
	})
	t.Run("stored_original_media", func(t *testing.T) {
		for _, binary := range []string{"ffmpeg", "ffprobe"} {
			if _, err := exec.LookPath(binary); err != nil {
				t.Skipf("%s is required for real stored audio coverage", binary)
			}
		}
		for _, withAudio := range []bool{true, false} {
			name := "without_audio"
			if withAudio {
				name = "above_50_MiB_with_audio"
			}
			t.Run(name, func(t *testing.T) {
				path := filepath.Join(t.TempDir(), "original.mov")
				args := []string{"-nostdin", "-v", "error", "-f", "lavfi", "-i", "color=c=blue:s=32x32:r=10:d=1"}
				if withAudio {
					args = append(args, "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=44100:duration=1", "-c:a", "aac")
				}
				args = append(args, "-c:v", "mpeg4", "-t", "1", "-movflags", "+faststart", path)
				if output, err := exec.CommandContext(ctx, "ffmpeg", args...).CombinedOutput(); err != nil {
					t.Fatalf("create stored MOV: %v: %s", err, output)
				}
				if withAudio {
					file, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0600)
					if err != nil {
						t.Fatal(err)
					}
					info, err := file.Stat()
					if err != nil {
						_ = file.Close()
						t.Fatal(err)
					}
					// A real, sparse MOV free atom makes this valid source exceed the
					// upload limit without synthesizing a long or high-bitrate movie.
					var atom [8]byte
					binary.BigEndian.PutUint32(atom[:4], uint32(storageVideoMaxBytes))
					copy(atom[4:], "free")
					if _, err := file.Write(atom[:]); err != nil {
						_ = file.Close()
						t.Fatal(err)
					}
					truncateErr := file.Truncate(info.Size() + storageVideoMaxBytes)
					closeErr := file.Close()
					if truncateErr != nil || closeErr != nil {
						t.Fatalf("pad MOV: truncate=%v close=%v", truncateErr, closeErr)
					}
				}
				info, err := os.Stat(path)
				if err != nil {
					t.Fatal(err)
				}
				object.Bytes = info.Size()
				if err := db.Save(&object).Error; err != nil {
					t.Fatal(err)
				}
				files.Store("/private-audio/owner/original.mov", path)
				before := reads.Load()
				data, duration, err := ExtractStoredVideoAudioWAV(ownerContext, "server:source")
				if reads.Load() != before+1 {
					t.Fatalf("expected one original-source read, got %d", reads.Load()-before)
				}
				if !withAudio {
					if err == nil || err.Error() != "视频没有可用音轨" || len(data) != 0 || duration != 0 {
						t.Fatalf("missing audio must fail explicitly: data=%d duration=%d err=%v", len(data), duration, err)
					}
					return
				}
				if err != nil || duration < 900 || duration > 1100 || len(data) < 44 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
					t.Fatalf("large stored video did not yield WAV: data=%d duration=%d err=%v", len(data), duration, err)
				}
				audioPath := filepath.Join(t.TempDir(), "extracted.wav")
				if err := os.WriteFile(audioPath, data, 0600); err != nil {
					t.Fatal(err)
				}
				if output, err := exec.CommandContext(ctx, "ffmpeg", "-nostdin", "-v", "error", "-i", audioPath, "-f", "null", "-").CombinedOutput(); err != nil {
					t.Fatalf("decode stored-source WAV: %v: %s", err, output)
				}
				upload, err := os.Open(path)
				if err != nil {
					t.Fatal(err)
				}
				defer upload.Close()
				if _, _, err := ExtractAudioWAV(ctx, upload); err == nil || !strings.Contains(err.Error(), "50 MB") {
					t.Fatalf("upload path lost its 50 MiB limit: %v", err)
				}
			})
		}
	})
}
