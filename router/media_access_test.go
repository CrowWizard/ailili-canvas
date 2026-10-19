package router

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	imagepkg "image"
	"image/jpeg"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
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

// Called from the existing real-user consumer fixture so all DB assertions use
// its single isolated PostgreSQL schema, not a second global repository DB.
func assertMediaConsumerBoundaries(t *testing.T, db *gorm.DB, engine *gin.Engine, ownerCookie *http.Cookie) {
	t.Helper()
	config.Cfg.PublicBaseURL = "https://canvas.test"
	config.Cfg.MediaBrowserTTLSeconds = 1800
	config.Cfg.MediaUpstreamTTLSeconds = 7200
	owner, ok := service.CurrentAuthUser(ownerCookie.Value)
	if !ok {
		t.Fatal("missing owner session")
	}
	ownerCtx := service.WithUserSession(context.Background(), owner, ownerCookie.Value)
	assertBatchedMediaConsumerBoundaries(t, db, engine, ownerCookie)
	metadata := authCall(engine, "GET", "/api/files/media", "", ownerCookie, "", nil)
	var info struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(metadata.Body.Bytes(), &info); err != nil {
		t.Fatal(err)
	}
	expiresAt, _ := info.Data["expiresAt"].(string)
	if metadata.Code != 200 || expiresAt == "" {
		t.Fatalf("metadata access missing: %s", metadata.Body.String())
	}
	if _, err := time.Parse(time.RFC3339, expiresAt); err != nil {
		t.Fatalf("invalid metadata expiry: %v", err)
	}
	if _, exists := info.Data["publicUrl"]; exists {
		t.Fatal("metadata exposes publicUrl")
	}
	browserURL, _ := info.Data["url"].(string)
	if browserURL == "" || strings.Contains(browserURL, ownerCookie.Value) {
		t.Fatal("browser URL missing or exposes account JWT")
	}
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		request := httptest.NewRequest(method, "http://canvas.test"+browserURL, nil)
		request.AddCookie(ownerCookie)
		request.Header.Set("Range", "bytes=1-3")
		request.Header.Set("If-None-Match", `"etag"`)
		response := httptest.NewRecorder()
		engine.ServeHTTP(response, request)
		if response.Code != 200 || response.Body.Len() != 0 || !strings.HasPrefix(response.Header().Get("X-Accel-Redirect"), "/_protected_storage/silo:9000/auth-media/media.txt?") {
			t.Fatalf("Go did not delegate %s: status=%d headers=%v body=%s", method, response.Code, response.Header(), response.Body.String())
		}
		if response.Header().Get("Cross-Origin-Resource-Policy") != "same-origin" {
			t.Fatalf("unsafe browser media headers: %v", response.Header())
		}
	}
	assertAuthStatus(t, authCall(engine, "GET", browserURL, "", nil, "", nil), http.StatusUnauthorized)
	assertAuthStatus(t, authCall(engine, "GET", strings.Replace(browserURL, "/media/content", "/other/content", 1), "", ownerCookie, "", nil), http.StatusForbidden)

	sign := func(claims jwt.Claims) string {
		text, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(config.Cfg.JWTSecret))
		if err != nil {
			t.Fatal(err)
		}
		return text
	}
	otherSession := sign(jwt.MapClaims{"userId": owner.ID, "sub": owner.ID, "jti": "different-current-login"})
	assertAuthStatus(t, authCall(engine, "GET", browserURL, "", &http.Cookie{Name: service.SessionCookieName, Value: otherSession}, "", nil), http.StatusForbidden)
	hash := sha256.Sum256([]byte(ownerCookie.Value))
	expired := sign(jwt.MapClaims{"iss": "canvas-media", "sub": owner.ID, "objectId": "media", "purpose": "browser", "sessionHash": hex.EncodeToString(hash[:]), "exp": time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC).Unix()})
	gone := authCall(engine, "GET", "/api/files/media/content?ticket="+expired, "", ownerCookie, "", nil)
	if gone.Code != http.StatusGone || !strings.Contains(gone.Body.String(), `"code":"MEDIA_TICKET_EXPIRED"`) {
		t.Fatalf("expired browser ticket status: %d %s", gone.Code, gone.Body.String())
	}
	assertAuthStatus(t, authCall(engine, "GET", "/api/files/media/content?ticket=forged", "", ownerCookie, "", nil), http.StatusForbidden)
	thumbnailURL := strings.Replace(browserURL, "/content?", "/thumbnail?size=160&", 1)
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		assertAuthStatus(t, authCall(engine, method, thumbnailURL, "", nil, "", nil), http.StatusUnauthorized)
		assertAuthStatus(t, authCall(engine, method, thumbnailURL, "", ownerCookie, "https://other.test", nil), http.StatusForbidden)
		assertAuthStatus(t, authCall(engine, method, thumbnailURL, "", &http.Cookie{Name: service.SessionCookieName, Value: otherSession}, "", nil), http.StatusForbidden)
		assertAuthStatus(t, authCall(engine, method, "/api/files/media/thumbnail?size=160&ticket=forged", "", ownerCookie, "", nil), http.StatusForbidden)
		expiredThumbnail := authCall(engine, method, "/api/files/media/thumbnail?size=160&ticket="+expired, "", ownerCookie, "", nil)
		var expiredPayload struct {
			Code int `json:"code"`
			Data struct {
				Code string `json:"code"`
			} `json:"data"`
		}
		if err := json.Unmarshal(expiredThumbnail.Body.Bytes(), &expiredPayload); err != nil || expiredThumbnail.Code != http.StatusGone || expiredPayload.Code != 1 || expiredPayload.Data.Code != "MEDIA_TICKET_EXPIRED" {
			t.Fatalf("expired thumbnail response: status=%d body=%s err=%v", expiredThumbnail.Code, expiredThumbnail.Body.String(), err)
		}
		// This fixture is text/plain: successful authorization must still reject
		// unsupported media without passing through its original content.
		for _, size := range []string{"160", "640", "1600"} {
			url := strings.Replace(browserURL, "/content?", "/thumbnail?size="+size+"&", 1)
			assertAuthStatus(t, authCall(engine, method, url, "", ownerCookie, "", nil), http.StatusUnsupportedMediaType)
		}
	}
	image := model.StorageObject{ID: "thumbnail-image", ProviderID: "server-s3", Bucket: "auth-media", ObjectKey: "thumbnail-image.jpg", MimeType: "image/jpeg", CreatedBy: owner.ID}
	if err := db.Create(&image).Error; err != nil {
		t.Fatal(err)
	}
	imageAccess, err := service.IssueStorageObjectAccess(ownerCtx, image.ID, service.MediaPurposeBrowser)
	if err != nil {
		t.Fatal(err)
	}
	previousLogDir := config.Cfg.AILogDir
	config.Cfg.AILogDir = t.TempDir() + "/logs/ai-calls"
	defer func() { config.Cfg.AILogDir = previousLogDir }()
	// HEAD reports pending without queuing or reading the missing upstream object.
	for _, size := range []string{"160", "640", "1600"} {
		url := strings.Replace(imageAccess.URL, "/content?", "/thumbnail?size="+size+"&", 1)
		assertAuthStatus(t, authCall(engine, "HEAD", url, "", ownerCookie, "", nil), http.StatusAccepted)
	}
	var queued int64
	if err := db.Model(&model.StorageThumbnailJob{}).Where("object_id = ?", image.ID).Count(&queued).Error; err != nil || queued != 0 {
		t.Fatalf("HEAD started background work: jobs=%d err=%v", queued, err)
	}
	pendingURL := strings.Replace(imageAccess.URL, "/content?", "/thumbnail?size=160&", 1)
	assertAuthStatus(t, authCall(engine, "GET", pendingURL, "", ownerCookie, "", nil), http.StatusAccepted)
	if err := db.Model(&model.StorageThumbnailJob{}).Where("object_id = ? AND status = ?", image.ID, model.StorageThumbnailPending).Count(&queued).Error; err != nil || queued != 1 {
		t.Fatalf("GET did not durably queue missing preview: jobs=%d err=%v", queued, err)
	}
	// Populate valid private derivatives only (the original does not exist).
	// A browser ticket for the original must serve every size without a new grant.
	identity, _ := json.Marshal([]any{"jpeg-sizes-v2", config.Cfg.StorageEndpoint, image.ProviderID, image.Bucket, image.SHA256, image.Bytes, image.MimeType, image.ID, image.ObjectKey, image.CreatedAt})
	cacheHash := sha256.Sum256(identity)
	cacheDir := filepath.Join(filepath.Dir(filepath.Dir(config.Cfg.AILogDir)), "media-thumbnails", hex.EncodeToString(cacheHash[:]))
	if err := os.MkdirAll(cacheDir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, size := range []int{160, 640, 1600} {
		var encoded bytes.Buffer
		if err := jpeg.Encode(&encoded, imagepkg.NewRGBA(imagepkg.Rect(0, 0, size, size/2)), nil); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(cacheDir, strconv.Itoa(size)+".jpg"), encoded.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
		url := strings.Replace(imageAccess.URL, "/content?", "/thumbnail?size="+strconv.Itoa(size)+"&", 1)
		response := authCall(engine, "GET", url, "", ownerCookie, "", nil)
		decoded, err := jpeg.Decode(bytes.NewReader(response.Body.Bytes()))
		if err != nil || response.Code != http.StatusOK || decoded.Bounds().Dx() != size || response.Header().Get("Content-Type") != "image/jpeg" || response.Header().Get("X-Accel-Redirect") != "" {
			t.Fatalf("cached derivative size=%d: status=%d decode=%v", size, response.Code, err)
		}
		head := authCall(engine, "HEAD", url, "", ownerCookie, "", nil)
		if head.Code != http.StatusOK || head.Body.Len() != 0 || head.Header().Get("Content-Length") != strconv.Itoa(encoded.Len()) {
			t.Fatalf("cached HEAD size=%d: status=%d headers=%v", size, head.Code, head.Header())
		}
		assertAuthStatus(t, authCall(engine, "GET", url, "", &http.Cookie{Name: service.SessionCookieName, Value: otherSession}, "", nil), http.StatusForbidden)
	}
	imageThumbnail := strings.Replace(imageAccess.URL, "/content?", "/thumbnail?size=160&", 1)
	if err := db.Model(&model.StorageObject{}).Where("id = ?", image.ID).Update("created_by", "different-owner").Error; err != nil {
		t.Fatal(err)
	}
	assertAuthStatus(t, authCall(engine, "GET", imageThumbnail, "", ownerCookie, "", nil), http.StatusForbidden)
	if err := db.Model(&model.StorageObject{}).Where("id = ?", image.ID).Update("created_by", owner.ID).Error; err != nil {
		t.Fatal(err)
	}

	upstreamResult := authCall(engine, "GET", "/api/files/media/access?purpose=upstream", "", ownerCookie, "", nil)
	var access struct {
		Data service.StorageMediaAccess `json:"data"`
	}
	if err := json.Unmarshal(upstreamResult.Body.Bytes(), &access); err != nil {
		t.Fatal(err)
	}
	exported, err := url.Parse(access.Data.URL)
	if err != nil || exported.Host != "canvas.test" || access.Data.ExpiresAt == "" {
		t.Fatalf("bad upstream access: %s", upstreamResult.Body.String())
	}
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		response := authCall(engine, method, exported.RequestURI(), "", nil, "", nil)
		if response.Code != 200 || response.Body.Len() != 0 || response.Header().Get("X-Accel-Redirect") == "" || response.Header().Get("Cross-Origin-Resource-Policy") != "" {
			t.Fatalf("upstream transfer failed: %d %v %s", response.Code, response.Header(), response.Body.String())
		}
	}
	assertAuthStatus(t, authCall(engine, "GET", "/media/files/media/content?ticket="+strings.Split(browserURL, "ticket=")[1], "", nil, "", nil), http.StatusForbidden)
	assertAuthStatus(t, authCall(engine, "GET", "/api/files/media/content?ticket="+exported.Query().Get("ticket"), "", ownerCookie, "", nil), http.StatusForbidden)
	upstreamExpired := sign(jwt.MapClaims{"iss": "canvas-media", "sub": owner.ID, "objectId": "media", "purpose": "upstream", "exp": int64(1)})
	gone = authCall(engine, "GET", "/media/files/media/content?ticket="+upstreamExpired, "", nil, "", nil)
	if gone.Code != http.StatusGone || !strings.Contains(gone.Body.String(), "MEDIA_TICKET_EXPIRED") {
		t.Fatalf("expired upstream ticket status: %d %s", gone.Code, gone.Body.String())
	}

	other := model.User{ID: "media-other-user", Username: "media-other-user", AffCode: "media-other-user", Role: model.UserRoleUser, Status: model.UserStatusActive}
	if err := db.Create(&other).Error; err != nil {
		t.Fatal(err)
	}
	otherToken := sign(jwt.MapClaims{"userId": other.ID, "sub": other.ID})
	otherCookie := &http.Cookie{Name: service.SessionCookieName, Value: otherToken}
	otherCtx := service.WithUserSession(context.Background(), model.PublicUser(other), otherToken)
	// Saving another user's storageKey in a project/asset reference is not a grant.
	for _, kind := range []string{model.StorageRefProject, model.StorageRefAsset} {
		ref := model.StorageObjectRef{ObjectID: "media", UserID: other.ID, RefType: kind, RefID: "client-forged-reference"}
		if err := db.Create(&ref).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{"/api/files/media", "/api/files/media/access?purpose=browser", "/api/files/media/access?purpose=upstream", browserURL, thumbnailURL} {
		assertAuthStatus(t, authCall(engine, "GET", path, "", otherCookie, "", nil), http.StatusForbidden)
	}
	if _, err := service.NormalizeStorageMediaURL(otherCtx, browserURL); !errors.Is(err, service.ErrMediaForbidden) {
		t.Fatalf("forged reference normalized: %v", err)
	}
	spoofedAdmin := service.WithUser(context.Background(), model.AuthUser{ID: other.ID, Role: model.UserRoleAdmin})
	if _, err := service.ReadableStorageObject(spoofedAdmin, "media"); !errors.Is(err, service.ErrMediaForbidden) {
		t.Fatalf("client/context role escalated permission: %v", err)
	}
	admin := model.User{ID: "media-admin-user", Username: "media-admin-user", AffCode: "media-admin-user", Role: model.UserRoleAdmin, Status: model.UserStatusActive}
	if err := db.Create(&admin).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := service.ReadableStorageObject(service.WithUser(context.Background(), model.AuthUser{ID: admin.ID}), "media"); err != nil {
		t.Fatalf("actual admin denied: %v", err)
	}
	for _, own := range []string{browserURL, "/api/files/media/content?ticket=already-expired", "https://media.example.test/media.txt?X-Amz-Signature=expired"} {
		stable, err := service.NormalizeStorageMediaURL(ownerCtx, own)
		if err != nil || stable != "/api/files/media/content" {
			t.Fatalf("stable normalization failed: %q %v", stable, err)
		}
		fresh, err := service.ResolveUpstreamMediaURL(ownerCtx, own)
		if err != nil || !strings.HasPrefix(fresh, "https://canvas.test/media/files/media/content?ticket=") {
			t.Fatalf("fresh dispatch URL failed: %q %v", fresh, err)
		}
	}
	publication := model.Asset{ID: "admin-published-media", Type: model.AssetTypeImage, URL: "/api/files/media/content"}
	if err := db.Create(&publication).Error; err != nil {
		t.Fatal(err)
	}
	publishedAccess, err := service.IssueStorageObjectAccess(otherCtx, "media", "upstream")
	if err != nil {
		t.Fatalf("published catalog consumer rejected: %v", err)
	}
	publishedURL, _ := url.Parse(publishedAccess.URL)
	if response := authCall(engine, "GET", publishedURL.RequestURI(), "", nil, "", nil); response.Code != 200 {
		t.Fatalf("published object content rejected: %s", response.Body.String())
	}
	if err := db.Delete(&publication).Error; err != nil {
		t.Fatal(err)
	}
	assertAuthStatus(t, authCall(engine, "GET", publishedURL.RequestURI(), "", nil, "", nil), http.StatusForbidden)
	if err := db.Model(&model.User{}).Where("id = ?", owner.ID).Update("status", model.UserStatusBan).Error; err != nil {
		t.Fatal(err)
	}
	assertAuthStatus(t, authCall(engine, "GET", exported.RequestURI(), "", nil, "", nil), http.StatusForbidden)
	assertAuthStatus(t, authCall(engine, "GET", thumbnailURL, "", ownerCookie, "", nil), http.StatusUnauthorized)
	if err := db.Model(&model.User{}).Where("id = ?", owner.ID).Update("status", model.UserStatusActive).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&model.StorageObject{}).Where("id = ?", "media").Update("deleted_at", "2026-10-17T00:00:00Z").Error; err != nil {
		t.Fatal(err)
	}
	assertAuthStatus(t, authCall(engine, "GET", exported.RequestURI(), "", nil, "", nil), http.StatusForbidden)
	assertAuthStatus(t, authCall(engine, "GET", thumbnailURL, "", ownerCookie, "", nil), http.StatusForbidden)
}

func TestMediaRequestLogsExcludeTicketQuery(t *testing.T) {
	var captured bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&captured)
	t.Cleanup(func() { log.SetOutput(previous) })
	engine := New()
	authCall(engine, "GET", "/media/files/media/content?ticket=private-ticket-never-log", "", nil, "", nil)
	if strings.Contains(captured.String(), "private-ticket-never-log") || strings.Contains(captured.String(), "?ticket=") {
		t.Fatalf("ticket leaked in Gin logs: %s", captured.String())
	}
	if !strings.Contains(captured.String(), "/media/files/media/content") {
		t.Fatal("path-only request diagnostic missing")
	}
}
