package router

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/CrowWizard/canvas/config"
	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/service"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"gorm.io/gorm"
)

// Runs inside the existing isolated real-user fixture; never initializes another global DB.
func assertBatchedMediaConsumerBoundaries(t *testing.T, db *gorm.DB, engine *gin.Engine, ownerCookie *http.Cookie) {
	t.Helper()
	owner, ok := service.CurrentAuthUser(ownerCookie.Value)
	if !ok {
		t.Fatal("missing batch owner session")
	}
	objects := []model.StorageObject{
		{ID: "batch-owned", ObjectKey: "batch/owned.jpg", CreatedBy: owner.ID},
		{ID: "batch-catalog", ObjectKey: "batch/catalog.jpg", CreatedBy: "another-owner"},
		{ID: "batch-cover", ObjectKey: "batch/cover.jpg", CreatedBy: "another-owner"},
		{ID: "batch-denied", ObjectKey: "batch/denied.jpg", CreatedBy: "another-owner"},
		{ID: "batch-deleted", ObjectKey: "batch/deleted.jpg", CreatedBy: owner.ID, DeletedAt: "2026-10-19T00:00:00Z"},
	}
	for index := range objects {
		objects[index].ProviderID = "server-s3"
		objects[index].Bucket = "auth-media"
		objects[index].MimeType = "image/jpeg"
	}
	if err := db.Create(&objects).Error; err != nil {
		t.Fatal(err)
	}
	assets := []model.Asset{
		{ID: "batch-catalog-grant", URL: "/api/files/batch-catalog/content?ticket=old"},
		{ID: "batch-cover-grant", CoverURL: "https://canvas.test/api/files/batch-cover/content?ticket=old"},
	}
	if err := db.Create(&assets).Error; err != nil {
		t.Fatal(err)
	}
	jobs := []model.StorageThumbnailJob{
		{ObjectID: "batch-owned", Status: model.StorageThumbnailReady, AvailableAt: time.Now()},
		{ObjectID: "batch-catalog", Status: model.StorageThumbnailRunning, AvailableAt: time.Now()},
		{ObjectID: "batch-denied", Status: model.StorageThumbnailReady, AvailableAt: time.Now()},
		{ObjectID: "batch-deleted", Status: model.StorageThumbnailReady, AvailableAt: time.Now()},
	}
	if err := db.Create(&jobs).Error; err != nil {
		t.Fatal(err)
	}
	body := `{"ids":["batch-owned","batch-catalog","batch-cover","batch-denied","batch-deleted","batch-missing","batch-owned"]}`
	objectQueries, catalogQueries := 0, 0
	callback := "batch_media_query_count"
	if err := db.Callback().Query().After("gorm:query").Register(callback, func(tx *gorm.DB) {
		switch tx.Statement.Table {
		case "storage_objects":
			objectQueries++
		case "assets":
			catalogQueries++
		}
	}); err != nil {
		t.Fatal(err)
	}
	defer db.Callback().Query().Remove(callback)
	response := authCall(engine, http.MethodPost, "/api/files/access", "", ownerCookie, "http://canvas.test", strings.NewReader(body))
	var access struct {
		Data service.StorageMediaAccessBatch `json:"data"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &access); err != nil || response.Code != http.StatusOK {
		t.Fatalf("batch access: %d %s %v", response.Code, response.Body.String(), err)
	}
	if objectQueries != 1 || catalogQueries != 1 {
		t.Fatalf("access batch used per-file reads: object queries=%d catalog queries=%d", objectQueries, catalogQueries)
	}
	if len(access.Data.Items) != 3 || len(access.Data.Errors) != 3 || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("partial access result: %s", response.Body.String())
	}
	for _, id := range []string{"batch-denied", "batch-deleted", "batch-missing"} {
		if access.Data.Errors[id].Status != http.StatusForbidden || access.Data.Errors[id].Msg != access.Data.Errors["batch-denied"].Msg || access.Data.Items[id].URL != "" {
			t.Fatalf("missing and denied IDs differ or expose capability: %s", response.Body.String())
		}
	}
	for id, item := range access.Data.Items {
		parsed, err := url.Parse(item.URL)
		if err != nil || parsed.Path != "/api/files/"+id+"/content" {
			t.Fatalf("wrong per-file URL: %+v %v", item, err)
		}
		claims := jwt.MapClaims{}
		if _, err := jwt.ParseWithClaims(parsed.Query().Get("ticket"), claims, func(*jwt.Token) (any, error) { return []byte(config.Cfg.JWTSecret), nil }, jwt.WithValidMethods([]string{"HS256"})); err != nil {
			t.Fatal(err)
		}
		if claims["objectId"] != id || claims["purpose"] != service.MediaPurposeBrowser || claims["sub"] != owner.ID || claims["sessionHash"] == "" || item.ExpiresAt == "" {
			t.Fatalf("ticket lost file/account/purpose/session binding: %+v", claims)
		}
	}
	ownedURL := access.Data.Items["batch-owned"].URL
	assertAuthStatus(t, authCall(engine, http.MethodGet, strings.Replace(ownedURL, "/batch-owned/", "/batch-catalog/", 1), "", ownerCookie, "", nil), http.StatusForbidden)
	assertAuthStatus(t, authCall(engine, http.MethodGet, strings.Replace(ownedURL, "/api/", "/media/", 1), "", nil, "", nil), http.StatusForbidden)
	otherToken, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"userId": owner.ID, "sub": owner.ID, "jti": "batch-other-session"}).SignedString([]byte(config.Cfg.JWTSecret))
	if err != nil {
		t.Fatal(err)
	}
	assertAuthStatus(t, authCall(engine, http.MethodGet, ownedURL, "", &http.Cookie{Name: service.SessionCookieName, Value: otherToken}, "", nil), http.StatusForbidden)

	objectQueries, catalogQueries = 0, 0
	statusResponse := authCall(engine, http.MethodPost, "/api/files/thumbnails/status", "", ownerCookie, "http://canvas.test", strings.NewReader(body))
	var statuses struct {
		Data service.StorageThumbnailStatusBatch `json:"data"`
	}
	if err := json.Unmarshal(statusResponse.Body.Bytes(), &statuses); err != nil || statusResponse.Code != http.StatusOK {
		t.Fatalf("batch status: %d %s %v", statusResponse.Code, statusResponse.Body.String(), err)
	}
	if objectQueries != 1 || catalogQueries != 1 || len(statuses.Data.Items) != 3 || len(statuses.Data.Errors) != 3 {
		t.Fatalf("status ACL queries=%d/%d result=%s", objectQueries, catalogQueries, statusResponse.Body.String())
	}
	for id, want := range map[string]string{"batch-owned": "ready", "batch-catalog": "running", "batch-cover": "pending"} {
		if statuses.Data.Items[id].Status != want {
			t.Fatalf("status %s: got=%s want=%s", id, statuses.Data.Items[id].Status, want)
		}
	}
	var missingJobCount int64
	if err := db.Model(&model.StorageThumbnailJob{}).Where("object_id = ?", "batch-cover").Count(&missingJobCount).Error; err != nil || missingJobCount != 0 {
		t.Fatalf("status endpoint scheduled a job: count=%d err=%v", missingJobCount, err)
	}
	if err := db.Delete(&model.Asset{}, "id = ?", "batch-catalog-grant").Error; err != nil {
		t.Fatal(err)
	}
	revoked := authCall(engine, http.MethodPost, "/api/files/thumbnails/status", "", ownerCookie, "http://canvas.test", strings.NewReader(`{"ids":["batch-catalog"]}`))
	var revokedStatus struct { Data service.StorageThumbnailStatusBatch `json:"data"` }
	if err := json.Unmarshal(revoked.Body.Bytes(), &revokedStatus); err != nil || len(revokedStatus.Data.Items) != 0 || revokedStatus.Data.Errors["batch-catalog"].Status != http.StatusForbidden {
		t.Fatalf("ready/running status leaked after catalog grant revoked: %s %v", revoked.Body.String(), err)
	}
	for _, path := range []string{"/api/files/access", "/api/files/thumbnails/status"} {
		assertAuthStatus(t, authCall(engine, http.MethodPost, path, "", nil, "http://canvas.test", strings.NewReader(body)), http.StatusUnauthorized)
		assertAuthStatus(t, authCall(engine, http.MethodPost, path, "", ownerCookie, "https://foreign.test", strings.NewReader(body)), http.StatusForbidden)
		for _, invalid := range []string{`{"ids":[]}`, `{"ids":[""]}`, `{"ids":["batch-owned"],"purpose":"upstream"}`, `{"ids":["batch-owned"]} {}`} {
			assertAuthStatus(t, authCall(engine, http.MethodPost, path, "", ownerCookie, "http://canvas.test", strings.NewReader(invalid)), http.StatusBadRequest)
		}
		ids := make([]string, 101)
		for index := range ids {
			ids[index] = fmt.Sprintf("batch-unknown-%d", index)
		}
		tooMany, _ := json.Marshal(map[string]any{"ids": ids})
		assertAuthStatus(t, authCall(engine, http.MethodPost, path, "", ownerCookie, "http://canvas.test", strings.NewReader(string(tooMany))), http.StatusBadRequest)
	}
}
