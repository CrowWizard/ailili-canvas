package router

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/CrowWizard/canvas/config"
	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
	"github.com/CrowWizard/canvas/service"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type unreadAuthBody struct{ reads int }

func TestCanvasGraphVideoRouteIsRegistered(t *testing.T) {
	for _, route := range New().Routes() {
		if route.Method == http.MethodPost && route.Path == "/api/v1/canvas/projects/:id/graph/video" {
			return
		}
	}
	t.Fatal("relational video route missing")
}

func (body *unreadAuthBody) Read([]byte) (int, error) {
	body.reads++
	return 0, io.EOF
}

func TestAnonymousBusinessRoutesRejectBeforeHandler(t *testing.T) {
	engine := New()
	public := map[string]bool{
		"GET /api/health": true, "GET /api/health/live": true, "GET /api/health/ready": true,
		"POST /api/auth/login": true, "POST /api/auth/register": true, "POST /api/admin/login": true,
		"POST /api/auth/logout": true, "GET /api/auth/options": true, "GET /api/contact": true,
		"GET /api/showcase": true, "GET /api/showcase/:id": true,
		"GET /api/showcase/:id/files/:objectId/content":    true,
		"HEAD /api/showcase/:id/files/:objectId/content":   true,
		"GET /api/showcase/:id/files/:objectId/thumbnail":  true,
		"HEAD /api/showcase/:id/files/:objectId/thumbnail": true,
	}
	for _, route := range engine.Routes() {
		if public[route.Method+" "+route.Path] {
			delete(public, route.Method+" "+route.Path)
			continue
		}
		t.Run(route.Method+" "+route.Path, func(t *testing.T) {
			body := &unreadAuthBody{}
			request := httptest.NewRequest(route.Method, "http://canvas.test"+route.Path, body)
			request.Header.Set("X-Agent-Guest-Token", strings.Repeat("a", 64))
			request.AddCookie(&http.Cookie{Name: "infinite_canvas_anonymous_storage", Value: "legacy-anonymous"})
			recorder := httptest.NewRecorder()
			engine.ServeHTTP(recorder, request)
			if strings.HasPrefix(route.Path, "/media/files/") {
				assertAuthStatus(t, recorder, http.StatusForbidden)
				if body.reads != 0 {
					t.Fatal("invalid export ticket reached request body")
				}
				return
			}
			assertAuthStatus(t, recorder, http.StatusUnauthorized)
			if body.reads != 0 {
				t.Fatal("anonymous request reached handler body parsing")
			}
			assertExpiredAuthCookies(t, recorder)
		})
	}
	if len(public) != 0 {
		t.Fatalf("missing bootstrap routes: %v", public)
	}
	for _, test := range []struct{ method, path string }{
		{http.MethodPost, "/api/canvas/agent/guest"},
		{http.MethodPost, "/api/anonymous/files/session"},
		{http.MethodPost, "/api/health"},
		{http.MethodGet, "/api/auth/logout"},
		{http.MethodGet, "/api/new-business-route"},
	} {
		request := httptest.NewRequest(test.method, "http://canvas.test"+test.path, nil)
		recorder := httptest.NewRecorder()
		engine.ServeHTTP(recorder, request)
		assertAuthStatus(t, recorder, http.StatusUnauthorized)
	}
}

func TestAnonymousShowcaseThumbnailRejectsInvalidSizeBeforeStorageLookup(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "http://canvas.test/api/showcase/work/files/object/thumbnail?size=480", nil)
	recorder := httptest.NewRecorder()
	New().ServeHTTP(recorder, request)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("anonymous thumbnail request status = %d, want %d", recorder.Code, http.StatusBadRequest)
	}
}

func TestPublicLogoutExpiresCookiesWithoutAuthentication(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "http://canvas.test/api/auth/logout", nil)
	request.AddCookie(&http.Cookie{Name: service.SessionCookieName, Value: "invalid"})
	recorder := httptest.NewRecorder()
	New().ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("logout status = %d", recorder.Code)
	}
	assertExpiredAuthCookies(t, recorder)
}

func assertAuthStatus(t *testing.T, recorder *httptest.ResponseRecorder, want int) {
	t.Helper()
	var payload struct {
		Code int    `json:"code"`
		Data any    `json:"data"`
		Msg  string `json:"msg"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("invalid auth response: %s", recorder.Body.String())
	}
	if recorder.Code != want || payload.Code != 1 || payload.Data != nil || payload.Msg == "" {
		t.Fatalf("status=%d body=%s, want %d error envelope", recorder.Code, recorder.Body.String(), want)
	}
}

func assertExpiredAuthCookies(t *testing.T, recorder *httptest.ResponseRecorder) {
	t.Helper()
	want := map[string]bool{
		service.SessionCookieName + " /api":                      false,
		"infinite_canvas_anonymous_storage /api/anonymous/files": false,
		"infinite_canvas_anonymous_storage /api":                 false,
		"infinite_canvas_anonymous_storage /":                    false,
	}
	for _, cookie := range recorder.Result().Cookies() {
		key := cookie.Name + " " + cookie.Path
		if _, ok := want[key]; ok {
			if cookie.Value != "" || cookie.MaxAge != -1 || !cookie.Expires.Before(time.Now()) || !cookie.HttpOnly {
				t.Fatalf("cookie not expired: %+v", cookie)
			}
			want[key] = true
		}
	}
	for key, found := range want {
		if !found {
			t.Fatalf("missing expired cookie %s", key)
		}
	}
}

// Uses the existing explicit PostgreSQL test DSN, isolated in a disposable schema.
func authConsumerDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := strings.TrimSpace(os.Getenv("BILLING_TEST_DATABASE_DSN"))
	if dsn == "" {
		t.Skip("BILLING_TEST_DATABASE_DSN is required for auth consumer tests")
	}
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	sqlDB := stdlib.OpenDB(*cfg)
	base, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{})
	if err != nil {
		_ = sqlDB.Close()
		t.Fatal(err)
	}
	schema := "auth_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	quoted := pgx.Identifier{schema}.Sanitize()
	if err := base.Exec("CREATE SCHEMA " + quoted).Error; err != nil {
		_ = sqlDB.Close()
		t.Fatal(err)
	}
	previous := config.Cfg
	config.Cfg.StorageDriver = "postgres"
	config.Cfg.DatabaseSlowQueryThresholdMS = 200
	config.Cfg.AILogDir = t.TempDir() + "/logs/ai-calls"
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		connectionURL, err := url.Parse(dsn)
		if err != nil {
			t.Fatal(err)
		}
		parameters := connectionURL.Query()
		parameters.Set("search_path", schema)
		connectionURL.RawQuery = parameters.Encode()
		config.Cfg.DatabaseDSN = connectionURL.String()
	} else {
		config.Cfg.DatabaseDSN = dsn + " search_path=" + schema
	}
	config.Cfg.JWTSecret = "auth-consumer-test-secret"
	config.Cfg.JWTExpireHours = 24 * 365
	t.Cleanup(func() {
		config.Cfg = previous
		if err := base.Exec("DROP SCHEMA " + quoted + " CASCADE").Error; err != nil {
			t.Error(err)
		}
		_ = sqlDB.Close()
	})
	db, err := repository.DB()
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func authCall(engine *gin.Engine, method, path, token string, cookie *http.Cookie, origin string, body io.Reader) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, "http://canvas.test"+path, body)
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	if cookie != nil {
		request.AddCookie(cookie)
	}
	if origin != "" {
		request.Header.Set("Origin", origin)
	}
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, request)
	return recorder
}

func TestRealUserCookieAndBearerConsumerBoundaries(t *testing.T) {
	db := authConsumerDB(t)
	engine := New()
	registered := authCall(engine, "POST", "/api/auth/register", "", nil, "http://canvas.test", strings.NewReader(`{"username":"auth-user","password":"strong-test-password"}`))
	var payload struct {
		Code int               `json:"code"`
		Data model.AuthSession `json:"data"`
	}
	if err := json.Unmarshal(registered.Body.Bytes(), &payload); err != nil || registered.Code != 200 || payload.Code != 0 || payload.Data.Token == "" || payload.Data.User.ID == "" {
		t.Fatalf("register failed: %s (%v)", registered.Body.String(), err)
	}
	var cookie *http.Cookie
	for _, item := range registered.Result().Cookies() {
		if item.Name == service.SessionCookieName {
			cookie = item
		}
	}
	if cookie == nil || cookie.Value != payload.Data.Token || !cookie.HttpOnly || cookie.Path != "/api" || cookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("missing valid login cookie: %+v", cookie)
	}
	login := authCall(engine, "POST", "/api/auth/login", "", nil, "", strings.NewReader(`{"username":"auth-user","password":"strong-test-password"}`))
	if login.Code != 200 || !strings.Contains(login.Body.String(), payload.Data.User.ID) {
		t.Fatalf("login failed: %s", login.Body.String())
	}
	loginCookieFound := false
	for _, item := range login.Result().Cookies() {
		if item.Name == service.SessionCookieName && item.Value != "" && item.HttpOnly {
			loginCookieFound = true
		}
	}
	if !loginCookieFound {
		t.Fatal("password login did not issue a session cookie")
	}
	options := authCall(engine, "GET", "/api/auth/options", "", nil, "", nil)
	var optionPayload struct {
		Code int             `json:"code"`
		Data map[string]bool `json:"data"`
	}
	if err := json.Unmarshal(options.Body.Bytes(), &optionPayload); err != nil || options.Code != 200 || optionPayload.Code != 0 || len(optionPayload.Data) != 1 || !optionPayload.Data["allowRegister"] {
		t.Fatalf("unexpected bootstrap options: %s (%v)", options.Body.String(), err)
	}
	assertAuthStatus(t, authCall(engine, "POST", "/api/admin/login", "", nil, "", strings.NewReader(`{"username":"auth-user","password":"strong-test-password"}`)), http.StatusForbidden)
	for _, credential := range []struct {
		token  string
		cookie *http.Cookie
	}{{payload.Data.Token, nil}, {"", cookie}} {
		me := authCall(engine, "GET", "/api/auth/me", credential.token, credential.cookie, "", nil)
		if me.Code != 200 || !strings.Contains(me.Body.String(), payload.Data.User.ID) {
			t.Fatalf("valid session rejected: %s", me.Body.String())
		}
		admin := authCall(engine, "GET", "/api/admin/users", credential.token, credential.cookie, "", nil)
		assertAuthStatus(t, admin, http.StatusForbidden)
	}
	t.Run("video submission lookup distinguishes unknown from accepted", func(t *testing.T) {
		const id = "client_video_task_recovery_lookup"
		for _, prefix := range []string{"/api/ai/videos/", "/api/v1/videos/"} {
			assertAuthStatus(t, authCall(engine, "GET", prefix+id, payload.Data.Token, nil, "", nil), http.StatusNotFound)
		}
		task := model.VideoTask{ID: id, UserID: payload.Data.User.ID, Model: "recovery-video", Status: "processing", ProviderStatus: "processing", Progress: 37}
		if err := db.Create(&task).Error; err != nil {
			t.Fatal(err)
		}
		for _, prefix := range []string{"/api/ai/videos/", "/api/v1/videos/"} {
			result := authCall(engine, "GET", prefix+id, payload.Data.Token, nil, "", nil)
			var confirmed struct {
				Code int `json:"code"`
				Data struct {
					ID       string `json:"id"`
					Status   string `json:"status"`
					Progress int    `json:"progress"`
				} `json:"data"`
			}
			if err := json.Unmarshal(result.Body.Bytes(), &confirmed); err != nil {
				t.Fatal(err)
			}
			if result.Code != http.StatusOK || confirmed.Code != 0 || confirmed.Data.ID != id || confirmed.Data.Status != "processing" || confirmed.Data.Progress != 37 {
				t.Fatalf("lost confirmed task state: %s", result.Body.String())
			}
		}
	})
	badBody := &unreadAuthBody{}
	crossOrigin := authCall(engine, "POST", "/api/v1/files", "", cookie, "https://other.test", badBody)
	assertAuthStatus(t, crossOrigin, http.StatusForbidden)
	if badBody.reads != 0 {
		t.Fatal("cross-origin cookie write reached upload handler")
	}
	proxyRequest := httptest.NewRequest("POST", "http://canvas.test/api/canvas/agent/sessions", strings.NewReader(`{"projectId":"local-project","local":true}`))
	proxyRequest.AddCookie(cookie)
	proxyRequest.Header.Set("Origin", "https://canvas.test")
	proxyRequest.Header.Set("X-Forwarded-Proto", "https")
	proxyResponse := httptest.NewRecorder()
	engine.ServeHTTP(proxyResponse, proxyRequest)
	if proxyResponse.Code != 200 || !strings.Contains(proxyResponse.Body.String(), `"projectId":"local-project"`) {
		t.Fatalf("same-origin proxy cookie write rejected: %s", proxyResponse.Body.String())
	}
	bearerWrite := authCall(engine, "POST", "/api/canvas/agent/sessions", payload.Data.Token, nil, "https://other.test", strings.NewReader(`{"projectId":"bearer-project","local":true}`))
	if bearerWrite.Code != 200 || !strings.Contains(bearerWrite.Body.String(), `"projectId":"bearer-project"`) {
		t.Fatalf("bearer write rejected: %s", bearerWrite.Body.String())
	}
	// Bearer credentials take precedence, never fall back to a valid cookie.
	assertAuthStatus(t, authCall(engine, "GET", "/api/auth/me", "forged", cookie, "", nil), http.StatusUnauthorized)
	claims := service.TokenClaims{UserID: "missing-user", Role: model.UserRoleAdmin}
	signed := func(claims service.TokenClaims) string {
		t.Helper()
		value, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(config.Cfg.JWTSecret))
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	assertAuthStatus(t, authCall(engine, "GET", "/api/auth/me", signed(claims), nil, "", nil), http.StatusUnauthorized)
	claims.UserID = payload.Data.User.ID
	assertAuthStatus(t, authCall(engine, "GET", "/api/admin/users", signed(claims), nil, "", nil), http.StatusForbidden)
	// A real user's old permanent JWT remains accepted; role comes from the DB.
	legacy := authCall(engine, "GET", "/api/auth/me", signed(claims), nil, "", nil)
	if legacy.Code != 200 || !strings.Contains(legacy.Body.String(), `"role":"user"`) {
		t.Fatalf("legacy token not resolved against real user: %s", legacy.Body.String())
	}
	var restoredCookie *http.Cookie
	for _, item := range legacy.Result().Cookies() {
		if item.Name == service.SessionCookieName {
			restoredCookie = item
		}
	}
	if restoredCookie == nil || restoredCookie.Value != signed(claims) || !restoredCookie.HttpOnly || restoredCookie.MaxAge != 0 || !restoredCookie.Expires.IsZero() {
		t.Fatalf("permanent bearer restoration did not establish a browser session: %+v", restoredCookie)
	}
	config.Cfg.StorageProvider = "s3"
	config.Cfg.StorageEndpoint = "http://silo:9000"
	config.Cfg.StorageRegion = "us-east-1"
	config.Cfg.StorageBucket = "auth-media"
	config.Cfg.StorageAccessKey = "test-access"
	config.Cfg.StorageSecretKey = "test-secret"
	config.Cfg.StoragePublicURL = "https://media.example.test"
	config.Cfg.StoragePathStyle = true
	object := model.StorageObject{ID: "media", ProviderID: "server-s3", Bucket: "auth-media", ObjectKey: "media.txt", MimeType: "text/plain", CreatedBy: payload.Data.User.ID}
	if err := db.Create(&object).Error; err != nil {
		t.Fatal(err)
	}
	anonymousMedia := authCall(engine, "GET", "/api/files/media/content", "", nil, "", nil)
	assertAuthStatus(t, anonymousMedia, http.StatusUnauthorized)
	assertAuthStatus(t, authCall(engine, "GET", "/api/files/media/content", "", restoredCookie, "", nil), http.StatusForbidden)
	assertMediaConsumerBoundaries(t, db, engine, restoredCookie)
	if err := db.Model(&model.User{}).Where("id = ?", payload.Data.User.ID).Update("role", model.UserRoleAdmin).Error; err != nil {
		t.Fatal(err)
	}
	adminLogin := authCall(engine, "POST", "/api/admin/login", "", nil, "", strings.NewReader(`{"username":"auth-user","password":"strong-test-password"}`))
	var adminCookie *http.Cookie
	for _, item := range adminLogin.Result().Cookies() {
		if item.Name == service.SessionCookieName {
			adminCookie = item
		}
	}
	if adminLogin.Code != 200 || adminCookie == nil || !adminCookie.HttpOnly || adminCookie.Value == "" {
		t.Fatalf("admin login cookie failed: %s", adminLogin.Body.String())
	}
	adminUsers := authCall(engine, "GET", "/api/admin/users", "", adminCookie, "", nil)
	if adminUsers.Code != 200 || !strings.Contains(adminUsers.Body.String(), payload.Data.User.ID) {
		t.Fatalf("real admin session rejected: %s", adminUsers.Body.String())
	}
	if err := db.Model(&model.User{}).Where("id = ?", payload.Data.User.ID).Update("role", model.UserRoleGuest).Error; err != nil {
		t.Fatal(err)
	}
	assertAuthStatus(t, authCall(engine, "GET", "/api/auth/me", payload.Data.Token, nil, "", nil), http.StatusUnauthorized)
	if err := db.Model(&model.User{}).Where("id = ?", payload.Data.User.ID).Update("role", model.UserRoleUser).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&model.User{}).Where("id = ?", payload.Data.User.ID).Update("status", model.UserStatusBan).Error; err != nil {
		t.Fatal(err)
	}
	assertAuthStatus(t, authCall(engine, "GET", "/api/auth/me", payload.Data.Token, nil, "", nil), http.StatusUnauthorized)
	assertAuthStatus(t, authCall(engine, "GET", "/api/auth/me", "", cookie, "", nil), http.StatusUnauthorized)
	logout := authCall(engine, "POST", "/api/auth/logout", "", cookie, "http://canvas.test", nil)
	if logout.Code != 200 {
		t.Fatalf("logout failed: %s", logout.Body.String())
	}
	assertExpiredAuthCookies(t, logout)
	var stored model.User
	if err := db.First(&stored, "id = ?", payload.Data.User.ID).Error; err != nil || stored.Status != model.UserStatusBan {
		t.Fatalf("logout changed user data: %+v %v", stored, err)
	}
}

func TestPublicAuthMutationsRejectCrossOriginBeforeHandlers(t *testing.T) {
	engine := New()
	for _, path := range []string{"/api/auth/login", "/api/auth/register", "/api/admin/login", "/api/auth/logout"} {
		t.Run(path, func(t *testing.T) {
			body := &unreadAuthBody{}
			request := httptest.NewRequest(http.MethodPost, "http://canvas.test"+path, body)
			request.Header.Set("Origin", "https://other.test")
			request.AddCookie(&http.Cookie{Name: service.SessionCookieName, Value: "existing-session"})
			recorder := httptest.NewRecorder()
			engine.ServeHTTP(recorder, request)
			assertAuthStatus(t, recorder, http.StatusForbidden)
			if body.reads != 0 || len(recorder.Result().Cookies()) != 0 {
				t.Fatal("cross-origin bootstrap reached handler or changed cookies")
			}
			if recorder.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("auth rejection is cacheable")
			}
		})
	}
}
