package handler

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/service"
)

// StorageConfig 返回公开存储配置。
func StorageConfig(w http.ResponseWriter, r *http.Request) {
	config, err := service.PublicStorageConfig()
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, config)
}

// SaveUserStorageProvider 保存用户配置的存储提供商。
func SaveUserStorageProvider(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Provider service.UserStorageProviders `json:"provider"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		Fail(w, "配置内容格式错误")
		return
	}
	config, err := service.SaveCurrentUserStorageProvider(r.Context(), request.Provider)
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, config)
}

// MeasureUserStorageProvider 统计用户存储提供商的已用容量。
func MeasureUserStorageProvider(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Provider service.StorageObjectProviderInput `json:"provider"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		Fail(w, "配置内容格式错误")
		return
	}
	result, err := service.MeasureUserStorageProvider(r.Context(), request.Provider)
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, result)
}

// UserStorageUsage 返回当前用户的对象存储用量。
func UserStorageUsage(w http.ResponseWriter, r *http.Request) {
	usage, err := service.CurrentUserStorageUsage(r.Context())
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, usage)
}

func UserStorageCategories(w http.ResponseWriter, r *http.Request) {
	items, err := service.CurrentUserStorageCategories(r.Context())
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, items)
}

func UserStorageProjects(w http.ResponseWriter, r *http.Request) {
	items, err := service.CurrentUserStorageProjects(r.Context(), parseQuery(r))
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, items)
}

func UserStorageFiles(w http.ResponseWriter, r *http.Request) {
	items, err := service.CurrentUserStorageFiles(r.Context(), parseQuery(r), r.URL.Query().Get("projectId"))
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, items)
}

func UserStorageDeletePreview(w http.ResponseWriter, r *http.Request) {
	items, err := service.CurrentUserStorageDeletePreview(r.Context(),
		strings.Split(r.URL.Query().Get("ids"), ","), parseQuery(r))
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, items)
}

// CleanupUserStorageOrphans 清理当前用户未引用的对象。
func CleanupUserStorageOrphans(w http.ResponseWriter, r *http.Request) {
	result, err := service.CleanupCurrentUserOrphanStorage(r.Context())
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, result)
}

// UploadFile 上传文件到对象存储。
func UploadFile(w http.ResponseWriter, r *http.Request) {
	file, header, err := r.FormFile("file")
	if err != nil {
		Fail(w, "请选择要上传的文件")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil {
		FailError(w, err)
		return
	}
	contentType := header.Header.Get("Content-Type")
	if strings.TrimSpace(contentType) == "" {
		contentType = http.DetectContentType(data)
	}
	var provider *service.StorageObjectProviderInput
	if raw := strings.TrimSpace(r.FormValue("provider")); raw != "" {
		var parsed service.StorageObjectProviderInput
		if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
			Fail(w, "用户对象存储配置格式错误")
			return
		}
		provider = &parsed
	}
	object, err := service.UploadStorageObjectWithProvider(r.Context(), header.Filename, contentType, data, provider)
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, object)
}

// RegisterDirectFile 登记浏览器已直传至用户 WebDAV 的文件。
func RegisterDirectFile(w http.ResponseWriter, r *http.Request) {
	var request service.DirectStorageObjectInput
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		Fail(w, "文件信息格式错误")
		return
	}
	object, err := service.RegisterDirectStorageObject(r.Context(), request)
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, object)
}

// PresignFile 签发浏览器直传对象存储的临时 PUT 地址。
func PresignFile(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Filename string `json:"filename"`
		MimeType string `json:"mimeType"`
		Bytes    int64  `json:"bytes"`
		Kind     string `json:"kind"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		Fail(w, "文件信息格式错误")
		return
	}
	result, err := service.PresignStorageUpload(r.Context(), request.Filename, request.MimeType, request.Bytes, request.Kind)
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, result)
}

// CompleteFile 验证浏览器直传对象并登记存储索引。
func CompleteFile(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		Fail(w, "文件信息格式错误")
		return
	}
	object, err := service.CompletePresignedStorageUpload(r.Context(), request.Token)
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, object)
}

// DeleteFile 删除文件。
func DeleteFile(w http.ResponseWriter, r *http.Request, id string) {
	var request struct {
		Provider *service.StorageObjectProviderInput `json:"provider"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&request)
	}
	if err := service.DeleteStorageObject(r.Context(), id, request.Provider); err != nil {
		FailError(w, err)
		return
	}
	OK(w, true)
}

// DeleteDirectFileRecord 删除浏览器已直接删除的 WebDAV 文件索引。
func DeleteDirectFileRecord(w http.ResponseWriter, r *http.Request, id string) {
	if err := service.DeleteDirectStorageObjectRecord(r.Context(), id); err != nil {
		FailError(w, err)
		return
	}
	OK(w, true)
}

// FileContent validates browser media tickets; Nginx alone transfers file bytes.
func FileContent(w http.ResponseWriter, r *http.Request, id string) {
	serveStorageContent(w, r, id, service.MediaPurposeBrowser)
}

// FileThumbnail only serves authenticated private derivatives, never originals.
func FileThumbnail(w http.ResponseWriter, r *http.Request, id string) {
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if !service.BrowserMediaRequestAllowed(r) {
		failMediaAccess(w, service.ErrMediaForbidden)
		return
	}
	sizeText := r.URL.Query()["size"]
	if len(sizeText) != 1 || (sizeText[0] != "32" && sizeText[0] != "160" && sizeText[0] != "640" && sizeText[0] != "1600") {
		FailWithStatus(w, http.StatusBadRequest, "size 必须为 32、160、640 或 1600")
		return
	}
	size, _ := strconv.Atoi(sizeText[0])
	file, err := service.StorageObjectThumbnail(r.Context(), id, r.URL.Query().Get("ticket"), r.Method, size)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrThumbnailSize):
			FailWithStatus(w, http.StatusBadRequest, "size 必须为 32、160、640 或 1600")
		case errors.Is(err, service.ErrThumbnailMissing):
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Retry-After", "2")
			FailWithStatus(w, http.StatusAccepted, "预览正在后台生成")
		case errors.Is(err, service.ErrThumbnailUnsupported):
			FailWithStatus(w, http.StatusUnsupportedMediaType, "该媒体不支持缩略图")
		case errors.Is(err, service.ErrThumbnailTimeout):
			FailWithStatus(w, http.StatusGatewayTimeout, "缩略图生成超时")
		case errors.Is(err, service.ErrThumbnailGeneration):
			w.Header().Set("Cache-Control", "no-store")
			FailWithStatus(w, http.StatusServiceUnavailable, "预览后台生成失败")
		default:
			failMediaAccess(w, err)
		}
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		FailWithStatus(w, http.StatusInternalServerError, "读取缩略图失败")
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	http.ServeContent(w, r, "thumbnail.jpg", info.ModTime(), file)
}

func UpstreamFileContent(w http.ResponseWriter, r *http.Request, id string) {
	serveStorageContent(w, r, id, service.MediaPurposeUpstream)
}

func serveStorageContent(w http.ResponseWriter, r *http.Request, id, purpose string) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if purpose == service.MediaPurposeBrowser {
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		if !service.BrowserMediaRequestAllowed(r) {
			failMediaAccess(w, service.ErrMediaForbidden)
			return
		}
	}
	object, redirect, err := service.StorageObjectContentRedirect(r.Context(), id, purpose, r.URL.Query().Get("ticket"), r.Method)
	if err != nil {
		failMediaAccess(w, err)
		return
	}
	// The internal transfer owns the media cache policy; retaining a control
	// response Cache-Control here makes Nginx emit duplicate header values.
	w.Header().Del("Cache-Control")
	w.Header().Set("Content-Type", object.MimeType)
	w.Header().Set("X-Accel-Redirect", redirect)
	w.WriteHeader(http.StatusOK)
}

// FileInfo returns authorized metadata and a fresh browser access URL.
func FileInfo(w http.ResponseWriter, r *http.Request, id string) {
	object, err := service.StorageObjectMetadataForUser(r.Context(), id)
	if err != nil {
		failMediaAccess(w, err)
		return
	}
	OK(w, object)
}

func FileAccess(w http.ResponseWriter, r *http.Request, id string) {
	access, err := service.IssueStorageObjectAccess(r.Context(), id, r.URL.Query().Get("purpose"))
	if err != nil {
		failMediaAccess(w, err)
		return
	}
	OK(w, access)
}

func failMediaAccess(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, service.ErrMediaTicketExpired):
		writeJSONWithStatus(w, http.StatusGone, response{Code: 1, Data: map[string]string{"code": "MEDIA_TICKET_EXPIRED"}, Msg: "媒体访问凭据已过期"})
	case errors.Is(err, service.ErrMediaAuthentication):
		FailWithStatus(w, http.StatusUnauthorized, "请先登录")
	case errors.Is(err, service.ErrMediaForbidden):
		FailWithStatus(w, http.StatusForbidden, "无权访问该媒体")
	default:
		FailWithStatus(w, http.StatusInternalServerError, "媒体访问失败")
	}
}

// AdminMeasureStorageProvider 管理员统计存储容量。
func AdminMeasureStorageProvider(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Index    int                    `json:"index"`
		Provider *model.StorageProvider `json:"provider"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		Fail(w, "配置内容格式错误")
		return
	}
	result, err := service.MeasureAdminStorageProvider(request.Index, request.Provider)
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, result)
}

// ProxyImage 代理图片请求（解决跨域和机器人检测问题）。
func ProxyImage(w http.ResponseWriter, r *http.Request) {
	targetURL := r.URL.Query().Get("url")
	if targetURL == "" {
		Fail(w, "url 参数不能为空")
		return
	}
	if !strings.HasPrefix(targetURL, "http://") && !strings.HasPrefix(targetURL, "https://") {
		Fail(w, "无效的 url")
		return
	}
	client := service.SafeProxyHTTPClient()
	req, err := http.NewRequest(http.MethodGet, targetURL, nil)
	if err != nil {
		FailError(w, err)
		return
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "image/avif,image/webp,image/apng,image/svg+xml,image/*,*/*;q=0.8")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")
	req.Header.Set("Cache-Control", "no-cache")
	req.Header.Set("Pragma", "no-cache")

	resp, err := client.Do(req)
	if err != nil {
		FailWithStatus(w, http.StatusBadGateway, "代理图片请求失败")
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		FailWithStatus(w, http.StatusBadGateway, "代理图片请求失败: "+resp.Status)
		return
	}
	contentType := resp.Header.Get("Content-Type")
	isImage := strings.HasPrefix(contentType, "image/")
	var data []byte
	if isImage {
		data, err = io.ReadAll(resp.Body)
		if err != nil {
			FailWithStatus(w, http.StatusBadGateway, "代理图片请求失败")
			return
		}
	}
	if contentType != "" {
		w.Header().Set("Content-Type", contentType)
	} else {
		w.Header().Set("Content-Type", "application/octet-stream")
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(resp.StatusCode)
	if isImage {
		_, _ = w.Write(data)
		return
	}
	_, _ = io.Copy(w, resp.Body)
}
