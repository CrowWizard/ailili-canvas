package middleware

import (
	"net/http"
	"strings"

	"github.com/CrowWizard/canvas/handler"
	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/service"
	"github.com/gin-gonic/gin"
)

// APIAuth is default-deny, including API paths added by future route groups.
func APIAuth(c *gin.Context) {
	path := c.Request.URL.Path
	if path != "/api" && !strings.HasPrefix(path, "/api/") {
		c.Next()
		return
	}
	c.Header("Cache-Control", "no-store")
	if publicAuthRoute(c.Request.Method, path) {
		if publicShowcaseRoute(c.Request.Method, path) {
			if user, ok := authUser(c); ok {
				c.Request = c.Request.WithContext(service.WithUser(c.Request.Context(), user))
			}
		}
		if c.Request.Method == http.MethodPost && !service.CookieWriteOriginAllowed(c.Request) {
			handler.FailWithStatus(c.Writer, http.StatusForbidden, "不允许跨站修改请求")
			c.Abort()
			return
		}
		c.Next()
		return
	}
	UserAuth(c)
}

func publicAuthRoute(method, path string) bool {
	if publicShowcaseRoute(method, path) {
		return true
	}
	switch method {
	case http.MethodGet:
		return path == "/api/health" || path == "/api/health/live" || path == "/api/health/ready" || path == "/api/auth/options" || path == "/api/contact"
	case http.MethodPost:
		return path == "/api/auth/login" || path == "/api/auth/register" || path == "/api/admin/login" || path == "/api/auth/logout"
	}
	return false
}

func publicShowcaseRoute(method, path string) bool {
	if method != http.MethodGet && method != http.MethodHead {
		return false
	}
	if path == "/api/showcase" {
		return method == http.MethodGet
	}
	path, ok := strings.CutPrefix(path, "/api/showcase/")
	if !ok || path == "" {
		return false
	}
	workID, rest, hasRest := strings.Cut(path, "/")
	if workID == "" {
		return false
	}
	if !hasRest {
		return method == http.MethodGet
	}
	files, ok := strings.CutPrefix(rest, "files/")
	if !ok {
		return false
	}
	objectID, suffix, hasSuffix := strings.Cut(files, "/")
	return objectID != "" && hasSuffix && (suffix == "content" || suffix == "thumbnail")
}

func AdminAuth(c *gin.Context) {
	user, ok := service.UserFromContext(c.Request.Context())
	if !ok {
		user, ok = authUser(c)
	}
	if !ok {
		rejectAuthentication(c)
		return
	}
	if user.Role != model.UserRoleAdmin {
		handler.FailWithStatus(c.Writer, http.StatusForbidden, "需要管理员权限")
		c.Abort()
		return
	}
	c.Request = c.Request.WithContext(service.WithUser(c.Request.Context(), user))
	c.Next()
}

func UserAuth(c *gin.Context) {
	user, ok := authUser(c)
	if !ok {
		rejectAuthentication(c)
		return
	}
	if strings.TrimSpace(c.GetHeader("Authorization")) == "" && !service.CookieWriteOriginAllowed(c.Request) {
		handler.FailWithStatus(c.Writer, http.StatusForbidden, "不允许跨站修改请求")
		c.Abort()
		return
	}
	c.Request = c.Request.WithContext(service.WithUserSession(c.Request.Context(), user, service.RequestAuthToken(c.Request)))
	c.Next()
}

func rejectAuthentication(c *gin.Context) {
	service.ClearAuthCookies(c.Writer, c.Request)
	handler.FailWithStatus(c.Writer, http.StatusUnauthorized, "请先登录")
	c.Abort()
}

func NotFoundJSON(c *gin.Context) {
	c.JSON(http.StatusNotFound, gin.H{"code": 1, "data": nil, "msg": "接口不存在"})
}

func authUser(c *gin.Context) (model.AuthUser, bool) {
	token := service.RequestAuthToken(c.Request)
	if strings.TrimSpace(token) == "" {
		return model.AuthUser{}, false
	}
	return service.CurrentAuthUser(token)
}
