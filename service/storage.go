package service

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/robfig/cron/v3"
	"github.com/tigerowo/infinite-canvas/config"
	"github.com/tigerowo/infinite-canvas/model"
	"github.com/tigerowo/infinite-canvas/repository"
	"gorm.io/gorm"
)

// UploadedStorageObject 上传存储对象返回结果。
type UploadedStorageObject struct {
	ID         string `json:"id"`
	URL        string `json:"url"`
	StorageKey string `json:"storageKey"`
	Bytes      int64  `json:"bytes"`
	MimeType   string `json:"mimeType"`
}

type PresignedStorageUpload struct {
	UploadURL string `json:"uploadUrl"`
	Token     string `json:"token"`
}

type storageUploadToken struct {
	ID        string `json:"id"`
	Key       string `json:"key"`
	UserID    string `json:"userId"`
	MimeType  string `json:"mimeType"`
	Bytes     int64  `json:"bytes"`
	ExpiresAt int64  `json:"expiresAt"`
}

type DirectStorageObjectInput struct {
	Provider  StorageObjectProviderInput `json:"provider"`
	ObjectKey string                     `json:"objectKey"`
	MimeType  string                     `json:"mimeType"`
	Bytes     int64                      `json:"bytes"`
}

// DownloadedStorageObject 下载存储对象结果。
type DownloadedStorageObject struct {
	Object        model.StorageObject
	Stream        io.ReadCloser
	StatusCode    int
	ContentLength int64
	ContentRange  string
	AcceptRanges  bool
}

type storageObjectStream struct {
	Body          io.ReadCloser
	StatusCode    int
	ContentLength int64
	ContentRange  string
	AcceptRanges  bool
}

// StorageCapacityResult 存储容量统计结果。
type StorageCapacityResult struct {
	Bytes        int64  `json:"bytes"`
	LimitBytes   int64  `json:"limitBytes"`
	OverLimit    bool   `json:"overLimit"`
	CheckedAt    string `json:"checkedAt"`
	ProviderName string `json:"providerName"`
}

const defaultStorageCapacityLimitBytes int64 = 9 * 1024 * 1024 * 1024

var (
	storageCapacityCron     *cron.Cron
	storageCapacityOnce     sync.Once
	storageCapacityMu       sync.Mutex
	serverStorageHTTPClient = &http.Client{Timeout: 5 * time.Minute}
)

// HasAdminStorageProvider 检查管理员是否配置了有效的对象存储。
func HasAdminStorageProvider(storage model.PrivateStorageSetting) bool {
	for _, provider := range storage.Providers {
		if provider.Enabled && storageProviderConfigured(provider) {
			return true
		}
	}
	return false
}

func canUseGlobalStorage(ctx context.Context, storage model.PrivateStorageSetting) bool {
	user, ok := UserFromContext(ctx)
	if !ok || user.ID == "" || user.Role == model.UserRoleGuest {
		return false
	}
	return user.Role == model.UserRoleAdmin || storage.AllowUserGlobalProvider
}

// HasActiveCloudStorage 判断当前请求是否有可用的云存储。
func HasActiveCloudStorage(ctx context.Context) (bool, error) {
	return storageProviderConfigured(serverStorageProvider()), nil
}

// PublicStorageConfig 返回公开存储配置。
func PublicStorageConfig() (model.PublicStorageSetting, error) {
	if !storageProviderConfigured(serverStorageProvider()) {
		return model.PublicStorageSetting{Mode: "local"}, nil
	}
	return model.PublicStorageSetting{Mode: "server_sqlite_s3", AllowUserGlobalProvider: true}, nil
}

func serverStorageProvider() model.StorageProvider {
	if strings.ToLower(strings.TrimSpace(config.Cfg.StorageProvider)) != model.StorageProviderTypeS3 {
		return model.StorageProvider{}
	}
	return model.StorageProvider{
		ID: "server-s3", Type: model.StorageProviderTypeS3, Name: "服务端对象存储",
		Enabled: true, Endpoint: config.Cfg.StorageEndpoint, Region: config.Cfg.StorageRegion,
		Bucket: config.Cfg.StorageBucket, AccessKeyID: config.Cfg.StorageAccessKey,
		SecretAccessKey: config.Cfg.StorageSecretKey, PublicBaseURL: config.Cfg.StoragePublicURL,
		UsePathStyle: config.Cfg.StoragePathStyle,
	}
}

// StorageObjectInfo 获取存储对象元数据。
func StorageObjectInfo(id string) (model.StorageObject, error) {
	return repository.GetStorageObject(id)
}

// SaveCurrentUserStorageProvider 保存用户配置的存储提供商。
func SaveCurrentUserStorageProvider(ctx context.Context, incoming UserStorageProviders) (UserConfigPayload, error) {
	user, ok := UserFromContext(ctx)
	if !ok || user.ID == "" {
		return UserConfigPayload{}, errors.New("请先登录")
	}
	return UserConfigPayload{}, errors.New("不允许用户配置对象存储")
}

// UploadStorageObject 上传对象到存储。
func UploadStorageObject(ctx context.Context, filename string, contentType string, data []byte) (UploadedStorageObject, error) {
	return UploadStorageObjectWithProvider(ctx, filename, contentType, data, nil)
}

// PresignStorageUpload 签发浏览器直传 MinIO/S3 的短期地址。
func PresignStorageUpload(ctx context.Context, filename, contentType string, bytes int64) (PresignedStorageUpload, error) {
	user, ok := UserFromContext(ctx)
	if !ok || user.ID == "" || user.Role == model.UserRoleGuest {
		return PresignedStorageUpload{}, errors.New("请先登录")
	}
	if bytes <= 0 {
		return PresignedStorageUpload{}, errors.New("文件不能为空")
	}
	if err := allowStorageUpload(ctx, user.ID, "presign", 30); err != nil {
		return PresignedStorageUpload{}, err
	}
	pending, err := repository.CountPendingStorageUploads(user.ID)
	if err != nil {
		return PresignedStorageUpload{}, err
	}
	if pending >= 20 {
		return PresignedStorageUpload{}, errors.New("未完成上传过多，请完成或稍后重试")
	}
	provider := serverStorageProvider()
	if !storageProviderConfigured(provider) {
		return PresignedStorageUpload{}, errors.New("服务端对象存储未启用")
	}
	endpoint := strings.TrimSpace(config.Cfg.StoragePresignURL)
	if endpoint == "" {
		return PresignedStorageUpload{}, errors.New("未配置 STORAGE_PRESIGN_ENDPOINT")
	}
	contentType = strings.TrimSpace(contentType)
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	id := uuid.NewString()
	ext := path.Ext(filename)
	if ext == "" {
		ext = extensionForContentType(contentType)
	}
	key := strings.Trim(strings.Trim(provider.PathPrefix, "/")+"/"+user.ID+"/"+time.Now().Format("2006/01/02")+"/"+id+ext, "/")
	expiresAt := time.Now().Add(10 * time.Minute).Unix()
	uploadURL, err := presignS3Put(provider, endpoint, key, contentType, expiresAt)
	if err != nil {
		return PresignedStorageUpload{}, err
	}
	if err := repository.SavePendingStorageUpload(model.PendingStorageUpload{ID: id, ObjectKey: key, CreatedBy: user.ID, ExpiresAt: time.Unix(expiresAt, 0).UTC().Format(time.RFC3339Nano), CreatedAt: now()}); err != nil {
		return PresignedStorageUpload{}, err
	}
	payload, _ := json.Marshal(storageUploadToken{ID: id, Key: key, UserID: user.ID, MimeType: contentType, Bytes: bytes, ExpiresAt: expiresAt})
	signature := hmacSHA256([]byte(config.Cfg.JWTSecret), payload)
	return PresignedStorageUpload{UploadURL: uploadURL, Token: base64.RawURLEncoding.EncodeToString(payload) + "." + hex.EncodeToString(signature)}, nil
}

// CompletePresignedStorageUpload 校验浏览器直传对象并登记元数据。
func CompletePresignedStorageUpload(ctx context.Context, token string) (UploadedStorageObject, error) {
	user, ok := UserFromContext(ctx)
	if !ok || user.ID == "" {
		return UploadedStorageObject{}, errors.New("请先登录")
	}
	if err := allowStorageUpload(ctx, user.ID, "complete", 60); err != nil {
		return UploadedStorageObject{}, err
	}
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return UploadedStorageObject{}, errors.New("上传凭据无效")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return UploadedStorageObject{}, errors.New("上传凭据无效")
	}
	signature, err := hex.DecodeString(parts[1])
	if err != nil || !hmac.Equal(hmacSHA256([]byte(config.Cfg.JWTSecret), payload), signature) {
		return UploadedStorageObject{}, errors.New("上传凭据无效")
	}
	var input storageUploadToken
	if json.Unmarshal(payload, &input) != nil || input.UserID != user.ID || input.ExpiresAt < time.Now().Unix() {
		return UploadedStorageObject{}, errors.New("上传凭据已失效")
	}
	if object, err := repository.GetStorageObject(input.ID); err == nil {
		_ = repository.DeletePendingStorageUpload(input.ID)
		return UploadedStorageObject{ID: object.ID, URL: object.PublicURL, StorageKey: "server:" + object.ID, Bytes: object.Bytes, MimeType: object.MimeType}, nil
	}
	provider := serverStorageProvider()
	request, err := newS3Request(http.MethodHead, provider, input.Key, nil, 0)
	if err != nil {
		return UploadedStorageObject{}, err
	}
	response, err := serverStorageHTTPClient.Do(request)
	if err != nil {
		return UploadedStorageObject{}, err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return UploadedStorageObject{}, errors.New("上传对象不存在")
	}
	if response.ContentLength != input.Bytes {
		return UploadedStorageObject{}, errors.New("上传文件大小不一致")
	}
	object := model.StorageObject{ID: input.ID, ProviderID: provider.ID, Bucket: provider.Bucket, ObjectKey: input.Key, PublicURL: objectURL(provider, input.Key), MimeType: input.MimeType, Bytes: input.Bytes, Direct: true, CreatedBy: user.ID, CreatedAt: now()}
	if _, err := repository.SaveStorageObject(object); err != nil {
		return UploadedStorageObject{}, err
	}
	if err := repository.DeletePendingStorageUpload(input.ID); err != nil {
		return UploadedStorageObject{}, err
	}
	return UploadedStorageObject{ID: object.ID, URL: object.PublicURL, StorageKey: "server:" + object.ID, Bytes: object.Bytes, MimeType: object.MimeType}, nil
}

// UploadStorageObjectWithProvider 上传对象到服务端统一配置的存储。
func UploadStorageObjectWithProvider(ctx context.Context, filename string, contentType string, data []byte, _ *StorageObjectProviderInput) (UploadedStorageObject, error) {
	startedAt := time.Now()
	provider := serverStorageProvider()
	if !storageProviderConfigured(provider) {
		log.Printf("storage upload rejected provider=%q endpoint=%q region=%q bucket=%q path_style=%t public_url=%q access_key_set=%t secret_key_set=%t", provider.Type, provider.Endpoint, provider.Region, provider.Bucket, provider.UsePathStyle, provider.PublicBaseURL, provider.AccessKeyID != "", provider.SecretAccessKey != "")
		return UploadedStorageObject{}, errors.New("服务端对象存储未启用")
	}
	objectID := uuid.NewString()
	ext := path.Ext(filename)
	if ext == "" {
		ext = extensionForContentType(contentType)
	}
	userID := "anonymous"
	if user, ok := UserFromContext(ctx); ok && user.ID != "" {
		userID = user.ID
	}
	nowTime := time.Now()
	objectKey := strings.Trim(strings.Trim(provider.PathPrefix, "/")+"/"+userID+"/"+nowTime.Format("2006/01/02")+"/"+objectID+ext, "/")
	log.Printf("storage upload started object_id=%s user_id=%s endpoint=%q region=%q bucket=%q object_key=%q path_style=%t content_type=%q bytes=%d", objectID, userID, provider.Endpoint, provider.Region, provider.Bucket, objectKey, provider.UsePathStyle, contentType, len(data))
	sum := sha256.Sum256(data)
	if err := putStorageObject(provider, objectKey, contentType, data); err != nil {
		log.Printf("storage upload failed object_id=%s user_id=%s duration=%s err=%v", objectID, userID, time.Since(startedAt), err)
		return UploadedStorageObject{}, err
	}
	publicURL := objectURL(provider, objectKey)
	object := model.StorageObject{
		ID: objectID, ProviderID: provider.ID, Bucket: provider.Bucket, ObjectKey: objectKey, PublicURL: publicURL,
		MimeType: contentType, Bytes: int64(len(data)), SHA256: hex.EncodeToString(sum[:]), CreatedBy: userID, CreatedAt: now(),
	}
	if _, err := repository.SaveStorageObject(object); err != nil {
		log.Printf("storage metadata save failed object_id=%s user_id=%s duration=%s err=%v", objectID, userID, time.Since(startedAt), err)
		return UploadedStorageObject{}, err
	}
	url := "/api/files/" + objectID + "/content"
	if publicURL != "" {
		url = publicURL
	}
	log.Printf("storage upload completed object_id=%s user_id=%s duration=%s public_url_set=%t", objectID, userID, time.Since(startedAt), publicURL != "")
	return UploadedStorageObject{ID: objectID, URL: url, StorageKey: "server:" + objectID, Bytes: int64(len(data)), MimeType: contentType}, nil
}

// RegisterDirectStorageObject 登记浏览器已直传至用户 WebDAV 的对象。
func RegisterDirectStorageObject(ctx context.Context, input DirectStorageObjectInput) (UploadedStorageObject, error) {
	user, ok := UserFromContext(ctx)
	if !ok || user.ID == "" || user.Role == model.UserRoleGuest {
		return UploadedStorageObject{}, errors.New("请先登录")
	}
	settings, err := repository.GetSettings()
	if err != nil {
		return UploadedStorageObject{}, err
	}
	storage := normalizePrivateStorageSetting(settings.Private.Storage)
	if !storage.AllowUserProvider || input.Provider.Type != model.StorageProviderTypeWebDAV {
		return UploadedStorageObject{}, errors.New("用户 WebDAV 未启用")
	}
	provider := normalizeUserStorageProvider(input.Provider, ctx)
	if !provider.Enabled || !storageProviderConfigured(provider) {
		return UploadedStorageObject{}, errors.New("用户 WebDAV 配置不完整")
	}
	objectKey, err := cleanStoragePath(input.ObjectKey)
	if err != nil {
		return UploadedStorageObject{}, err
	}
	prefix := strings.Trim(path.Join(provider.PathPrefix, user.ID), "/") + "/"
	if !strings.HasPrefix(objectKey, prefix) {
		return UploadedStorageObject{}, errors.New("WebDAV 对象路径无效")
	}
	contentType := strings.TrimSpace(input.MimeType)
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	if input.Bytes < 0 {
		return UploadedStorageObject{}, errors.New("文件大小无效")
	}
	objectID := uuid.NewString()
	object := model.StorageObject{
		ID: objectID, ProviderID: provider.ID, ObjectKey: objectKey, MimeType: contentType,
		Bytes: input.Bytes, Direct: true, CreatedBy: user.ID, CreatedAt: now(),
	}
	if _, err := repository.SaveStorageObject(object); err != nil {
		return UploadedStorageObject{}, err
	}
	return UploadedStorageObject{
		ID: objectID, URL: "/api/files/" + objectID + "/content?direct=1", StorageKey: "server:" + objectID,
		Bytes: input.Bytes, MimeType: contentType,
	}, nil
}

// DeleteStorageObject 删除存储对象。
func DeleteStorageObject(ctx context.Context, id string, providerInput *StorageObjectProviderInput) error {
	object, err := repository.GetStorageObject(id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		return err
	}
	if user, ok := UserFromContext(ctx); ok && object.CreatedBy != "" && object.CreatedBy != user.ID {
		return errors.New("无权删除该对象")
	}
	provider := serverStorageProvider()
	provider, ok := findStorageProviderForObject(object, []model.StorageProvider{provider})
	if !ok {
		return errors.New("对象存储配置不存在")
	}
	if err := deleteStorageObjectData(provider, object.ObjectKey); err != nil {
		return err
	}
	return repository.DeleteStorageObjectRecord(id)
}

// DeleteDirectStorageObjectRecord 删除已由浏览器直接删除的 WebDAV 对象索引。
func DeleteDirectStorageObjectRecord(ctx context.Context, id string) error {
	object, err := repository.GetStorageObject(id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	user, ok := UserFromContext(ctx)
	if !ok || user.ID == "" || object.CreatedBy != user.ID || !object.Direct {
		return errors.New("无权删除该对象记录")
	}
	return repository.DeleteStorageObjectRecord(id)
}

// MeasureUserStorageProvider 统计用户存储提供商的已用容量。
func MeasureUserStorageProvider(ctx context.Context, providerInput StorageObjectProviderInput) (StorageCapacityResult, error) {
	provider := normalizeUserStorageProvider(providerInput, ctx)
	bytes, err := measureStorageProvider(provider)
	if err != nil {
		return StorageCapacityResult{}, err
	}
	checkedAt := now()
	return StorageCapacityResult{Bytes: bytes, LimitBytes: defaultStorageCapacityLimitBytes, OverLimit: bytes >= defaultStorageCapacityLimitBytes, CheckedAt: checkedAt, ProviderName: provider.Name}, nil
}

// MeasureAdminStorageProvider 管理员统计存储容量。
func MeasureAdminStorageProvider(index int, providerInput *model.StorageProvider) (StorageCapacityResult, error) {
	settings, err := repository.GetSettings()
	if err != nil {
		return StorageCapacityResult{}, err
	}
	settings = normalizeSettings(settings)
	storage := settings.Private.Storage
	if index < 0 || index >= len(storage.Providers) {
		return StorageCapacityResult{}, errors.New("对象存储配置不存在")
	}
	provider := storage.Providers[index]
	if providerInput != nil {
		provider = normalizeStorageProvider(*providerInput)
		provider.SecretAccessKey = storage.Providers[index].SecretAccessKey
		provider.Password = storage.Providers[index].Password
		if strings.TrimSpace(providerInput.SecretAccessKey) != "" {
			provider.SecretAccessKey = providerInput.SecretAccessKey
		}
		if strings.TrimSpace(providerInput.Password) != "" {
			provider.Password = providerInput.Password
		}
	}
	bytes, err := measureStorageProvider(provider)
	if err != nil {
		return StorageCapacityResult{}, err
	}
	checkedAt := now()
	limit := storage.CapacityLimitBytes
	if limit <= 0 {
		limit = defaultStorageCapacityLimitBytes
	}
	provider.CapacityBytes = bytes
	provider.CapacityCheckedAt = checkedAt
	provider.CapacityExceeded = bytes >= limit
	if provider.CapacityExceeded {
		provider.Enabled = false
	}
	storage.Providers[index] = provider
	settings.Private.Storage = storage
	if _, err := repository.SaveSettings(settings, now()); err != nil {
		return StorageCapacityResult{}, err
	}
	return StorageCapacityResult{Bytes: bytes, LimitBytes: limit, OverLimit: provider.CapacityExceeded, CheckedAt: checkedAt, ProviderName: provider.Name}, nil
}

// MeasureAllEnabledStorageProviders 统计所有启用的存储提供商的容量。
func MeasureAllEnabledStorageProviders() {
	settings, err := repository.GetSettings()
	if err != nil {
		log.Printf("storage capacity settings load failed err=%v", err)
		return
	}
	settings = normalizeSettings(settings)
	storage := settings.Private.Storage
	changed := false
	for i, provider := range storage.Providers {
		if !provider.Enabled {
			continue
		}
		bytes, err := measureStorageProvider(provider)
		if err != nil {
			log.Printf("storage capacity measure failed provider=%s err=%v", provider.Name, err)
			continue
		}
		provider.CapacityBytes = bytes
		provider.CapacityCheckedAt = now()
		provider.CapacityExceeded = bytes >= storage.CapacityLimitBytes
		if provider.CapacityExceeded {
			provider.Enabled = false
		}
		storage.Providers[i] = provider
		changed = true
	}
	if changed {
		settings.Private.Storage = storage
		if _, err := repository.SaveSettings(settings, now()); err != nil {
			log.Printf("storage capacity settings save failed err=%v", err)
		}
	}
}

// StartStorageCapacityScheduler 启动存储容量定时统计。
func StartStorageCapacityScheduler() {
	storageCapacityOnce.Do(func() {
		storageCapacityCron = cron.New()
		storageCapacityCron.Start()
	})
	RefreshStorageCapacityScheduler()
}

// RefreshStorageCapacityScheduler 刷新存储容量定时统计计划。
func RefreshStorageCapacityScheduler() {
	storageCapacityMu.Lock()
	defer storageCapacityMu.Unlock()
	if storageCapacityCron == nil {
		return
	}
	for _, entry := range storageCapacityCron.Entries() {
		storageCapacityCron.Remove(entry.ID)
	}
	settings, err := repository.GetSettings()
	if err != nil {
		log.Printf("load storage capacity setting failed err=%v", err)
		return
	}
	setting := normalizePrivateStorageSetting(settings.Private.Storage).CapacityCheck
	if setting.Enabled == nil || !*setting.Enabled {
		return
	}
	if _, err := storageCapacityCron.AddFunc(setting.Cron, MeasureAllEnabledStorageProviders); err != nil {
		log.Printf("add storage capacity cron failed cron=%s err=%v", setting.Cron, err)
	}
}

// DownloadStorageObject 下载存储对象内容。
func DownloadStorageObject(id string, rangeHeader string) (DownloadedStorageObject, error) {
	object, err := repository.GetStorageObject(id)
	if err != nil {
		return DownloadedStorageObject{}, err
	}

	provider := serverStorageProvider()
	if matched, ok := findStorageProviderForObject(object, []model.StorageProvider{provider}); ok && storageProviderConfigured(matched) {
		stream, readErr := getS3ObjectStream(matched, object.ObjectKey, rangeHeader)
		if readErr != nil {
			return DownloadedStorageObject{}, readErr
		}
		return downloadedStorageObject(object, stream), nil
	}
	return DownloadedStorageObject{}, errors.New("对象存储配置不存在")
}

func downloadedStorageObject(object model.StorageObject, stream storageObjectStream) DownloadedStorageObject {
	return DownloadedStorageObject{
		Object: object, Stream: stream.Body, StatusCode: stream.StatusCode,
		ContentLength: stream.ContentLength, ContentRange: stream.ContentRange, AcceptRanges: stream.AcceptRanges,
	}
}

func httpStorageObjectStream(response *http.Response, acceptRanges bool) storageObjectStream {
	return storageObjectStream{
		Body: response.Body, StatusCode: response.StatusCode, ContentLength: response.ContentLength,
		ContentRange: response.Header.Get("Content-Range"), AcceptRanges: acceptRanges,
	}
}

func storageDownloadStatus(status int) bool {
	return status >= 200 && status < 300 || status == http.StatusRequestedRangeNotSatisfiable
}

type storageByteRange struct {
	offset int64
	length int64
}

func parseStorageByteRange(value string, size int64) (storageByteRange, bool) {
	value = strings.TrimSpace(value)
	if size <= 0 || !strings.HasPrefix(strings.ToLower(value), "bytes=") {
		return storageByteRange{}, false
	}
	value = strings.TrimSpace(value[len("bytes="):])
	if value == "" || strings.Contains(value, ",") {
		return storageByteRange{}, false
	}
	parts := strings.SplitN(value, "-", 2)
	if len(parts) != 2 {
		return storageByteRange{}, false
	}
	if parts[0] == "" {
		suffix, err := strconv.ParseInt(parts[1], 10, 64)
		if err != nil || suffix <= 0 {
			return storageByteRange{}, false
		}
		if suffix > size {
			suffix = size
		}
		return storageByteRange{offset: size - suffix, length: suffix}, true
	}
	start, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || start < 0 || start >= size {
		return storageByteRange{}, false
	}
	end := size - 1
	if parts[1] != "" {
		end, err = strconv.ParseInt(parts[1], 10, 64)
		if err != nil || end < start {
			return storageByteRange{}, false
		}
		if end >= size {
			end = size - 1
		}
	}
	return storageByteRange{offset: start, length: end - start + 1}, true
}

// selectStorageProvider 按权重选择一个启用的存储提供商。
func selectStorageProvider(storage model.PrivateStorageSetting) (model.StorageProvider, error) {
	var candidates []model.StorageProvider
	for _, provider := range storage.Providers {
		if provider.Enabled && storageProviderConfigured(provider) {
			for i := 0; i < provider.Weight; i++ {
				candidates = append(candidates, provider)
			}
		}
	}
	if len(candidates) == 0 {
		return model.StorageProvider{}, errors.New("没有可用对象存储配置")
	}
	return candidates[int(time.Now().UnixNano())%len(candidates)], nil
}

func storageProviderConfigured(provider model.StorageProvider) bool {
	if provider.Endpoint == "" {
		return false
	}
	switch provider.Type {
	case model.StorageProviderTypeS3:
		return provider.Bucket != "" && provider.AccessKeyID != "" && provider.SecretAccessKey != "" && isPublicStorageBaseURL(provider.PublicBaseURL)
	case model.StorageProviderTypeWebDAV:
		return provider.Username != "" && provider.Password != ""
	default:
		return false
	}
}

func putStorageObject(provider model.StorageProvider, objectKey string, contentType string, data []byte) error {
	switch provider.Type {
	case model.StorageProviderTypeS3:
		return putS3Object(provider, objectKey, contentType, data)
	case model.StorageProviderTypeWebDAV:
		return putWebDAVObject(provider, objectKey, data)
	default:
		return errors.New("存储类型不支持")
	}
}

func deleteStorageObjectData(provider model.StorageProvider, objectKey string) error {
	switch provider.Type {
	case model.StorageProviderTypeS3:
		return deleteS3Object(provider, objectKey)
	case model.StorageProviderTypeWebDAV:
		return deleteWebDAVObject(provider, objectKey)
	default:
		return errors.New("存储类型不支持")
	}
}

func measureStorageProvider(provider model.StorageProvider) (int64, error) {
	switch provider.Type {
	case model.StorageProviderTypeS3:
		return measureS3Provider(provider)
	case model.StorageProviderTypeWebDAV:
		return measureWebDAVProvider(provider)
	default:
		return 0, errors.New("存储类型不支持")
	}
}

// putS3Object 上传对象到 S3 兼容存储。
func putS3Object(provider model.StorageProvider, objectKey string, contentType string, data []byte) error {
	request, err := newS3Request(http.MethodPut, provider, objectKey, bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return fmt.Errorf("构造对象存储请求失败: %w", err)
	}
	request.Header.Set("Content-Type", contentType)
	log.Printf("storage s3 request method=%s url=%q host=%q content_length=%d", request.Method, request.URL.String(), request.URL.Host, request.ContentLength)
	response, err := serverStorageHTTPClient.Do(request)
	if err != nil {
		return fmt.Errorf("请求对象存储失败 url=%q: %w", request.URL.String(), err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		return fmt.Errorf("对象存储上传失败 url=%q status=%s request_id=%q body=%s", request.URL.String(), response.Status, response.Header.Get("X-Amz-Request-Id"), string(body))
	}
	log.Printf("storage s3 response url=%q status=%s request_id=%q", request.URL.String(), response.Status, response.Header.Get("X-Amz-Request-Id"))
	return nil
}

// getS3ObjectStream 从 S3 兼容存储流式读取对象。
func getS3ObjectStream(provider model.StorageProvider, objectKey string, rangeHeader string) (storageObjectStream, error) {
	request, err := newS3Request(http.MethodGet, provider, objectKey, nil, 0)
	if err != nil {
		return storageObjectStream{}, err
	}
	if strings.TrimSpace(rangeHeader) != "" {
		request.Header.Set("Range", rangeHeader)
	}
	response, err := serverStorageHTTPClient.Do(request)
	if err != nil {
		return storageObjectStream{}, err
	}
	if !storageDownloadStatus(response.StatusCode) {
		_ = response.Body.Close()
		return storageObjectStream{}, fmt.Errorf("对象读取失败: %s", response.Status)
	}
	return httpStorageObjectStream(response, true), nil
}

// deleteS3Object 从 S3 兼容存储删除对象。
func deleteS3Object(provider model.StorageProvider, objectKey string) error {
	request, err := newS3Request(http.MethodDelete, provider, objectKey, nil, 0)
	if err != nil {
		return err
	}
	response, err := serverStorageHTTPClient.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		return fmt.Errorf("对象存储删除失败: %s %s", response.Status, string(body))
	}
	return nil
}

// measureS3Provider 统计 S3 存储桶的总容量。
func measureS3Provider(provider model.StorageProvider) (int64, error) {
	if provider.Endpoint == "" || provider.Bucket == "" || provider.AccessKeyID == "" || provider.SecretAccessKey == "" {
		return 0, errors.New("对象存储配置不完整")
	}
	var total int64
	var token string
	for {
		query := url.Values{}
		query.Set("list-type", "2")
		if token != "" {
			query.Set("continuation-token", token)
		}
		request, err := newS3RequestWithQuery(http.MethodGet, provider, "", query, nil, 0)
		if err != nil {
			return 0, err
		}
		response, err := serverStorageHTTPClient.Do(request)
		if err != nil {
			return 0, err
		}
		body, readErr := io.ReadAll(io.LimitReader(response.Body, 32*1024*1024))
		_ = response.Body.Close()
		if readErr != nil {
			return 0, readErr
		}
		if response.StatusCode < 200 || response.StatusCode >= 300 {
			return 0, fmt.Errorf("对象存储容量统计失败: %s %s", response.Status, string(body))
		}
		var result listBucketResult
		if err := xml.Unmarshal(body, &result); err != nil {
			return 0, err
		}
		for _, item := range result.Contents {
			total += item.Size
		}
		if !result.IsTruncated || strings.TrimSpace(result.NextContinuationToken) == "" {
			return total, nil
		}
		token = result.NextContinuationToken
	}
}

func newS3Request(method string, provider model.StorageProvider, objectKey string, body io.Reader, contentLength int64) (*http.Request, error) {
	return newS3RequestWithQuery(method, provider, objectKey, nil, body, contentLength)
}

func newS3RequestWithQuery(method string, provider model.StorageProvider, objectKey string, query url.Values, body io.Reader, contentLength int64) (*http.Request, error) {
	endpoint, err := url.Parse(strings.TrimRight(provider.Endpoint, "/"))
	if err != nil {
		return nil, err
	}
	escapedKey := strings.TrimLeft(objectKey, "/")
	if provider.UsePathStyle {
		endpoint.Path = strings.TrimRight(endpoint.Path, "/") + "/" + provider.Bucket + "/" + escapedKey
	} else {
		endpoint.Host = provider.Bucket + "." + endpoint.Host
		endpoint.Path = strings.TrimRight(endpoint.Path, "/") + "/" + escapedKey
	}
	if query != nil {
		endpoint.RawQuery = query.Encode()
	}
	request, err := http.NewRequest(method, endpoint.String(), body)
	if err != nil {
		return nil, err
	}
	if contentLength > 0 {
		request.ContentLength = contentLength
	}
	signS3Request(request, provider, escapedKey)
	return request, nil
}

func signS3Request(request *http.Request, provider model.StorageProvider, objectKey string) {
	nowTime := time.Now().UTC()
	amzDate := nowTime.Format("20060102T150405Z")
	dateStamp := nowTime.Format("20060102")
	payloadHash := "UNSIGNED-PAYLOAD"
	region := provider.Region
	if region == "" {
		region = "auto"
	}
	request.Header.Set("Host", request.URL.Host)
	request.Header.Set("X-Amz-Date", amzDate)
	request.Header.Set("X-Amz-Content-Sha256", payloadHash)
	canonicalURI := "/" + provider.Bucket + "/" + strings.ReplaceAll(url.PathEscape(objectKey), "%2F", "/")
	canonicalHeaders := "host:" + request.URL.Host + "\n" + "x-amz-content-sha256:" + payloadHash + "\n" + "x-amz-date:" + amzDate + "\n"
	signedHeaders := "host;x-amz-content-sha256;x-amz-date"
	canonicalRequest := request.Method + "\n" + canonicalURI + "\n" + request.URL.RawQuery + "\n" + canonicalHeaders + "\n" + signedHeaders + "\n" + payloadHash
	scope := dateStamp + "/" + region + "/s3/aws4_request"
	stringToSign := "AWS4-HMAC-SHA256\n" + amzDate + "\n" + scope + "\n" + sha256Hex([]byte(canonicalRequest))
	signature := hex.EncodeToString(hmacSHA256(signingKey(provider.SecretAccessKey, dateStamp, region), []byte(stringToSign)))
	request.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential="+provider.AccessKeyID+"/"+scope+", SignedHeaders="+signedHeaders+", Signature="+signature)
}

func signingKey(secret string, dateStamp string, region string) []byte {
	kDate := hmacSHA256([]byte("AWS4"+secret), []byte(dateStamp))
	kRegion := hmacSHA256(kDate, []byte(region))
	kService := hmacSHA256(kRegion, []byte("s3"))
	return hmacSHA256(kService, []byte("aws4_request"))
}

func presignS3Put(provider model.StorageProvider, rawEndpoint, objectKey, contentType string, expiresAt int64) (string, error) {
	endpoint, err := url.Parse(strings.TrimRight(rawEndpoint, "/"))
	if err != nil {
		return "", err
	}
	if provider.UsePathStyle {
		endpoint.Path = strings.TrimRight(endpoint.Path, "/") + "/" + provider.Bucket + "/" + strings.ReplaceAll(url.PathEscape(strings.TrimLeft(objectKey, "/")), "%2F", "/")
	} else {
		endpoint.Host = provider.Bucket + "." + endpoint.Host
		endpoint.Path = "/" + strings.ReplaceAll(url.PathEscape(strings.TrimLeft(objectKey, "/")), "%2F", "/")
	}
	nowTime := time.Now().UTC()
	amzDate, dateStamp := nowTime.Format("20060102T150405Z"), nowTime.Format("20060102")
	region := provider.Region
	if region == "" {
		region = "us-east-1"
	}
	credential := provider.AccessKeyID + "/" + dateStamp + "/" + region + "/s3/aws4_request"
	query := endpoint.Query()
	query.Set("X-Amz-Algorithm", "AWS4-HMAC-SHA256")
	query.Set("X-Amz-Credential", credential)
	query.Set("X-Amz-Date", amzDate)
	query.Set("X-Amz-Expires", strconv.FormatInt(expiresAt-time.Now().Unix(), 10))
	query.Set("X-Amz-SignedHeaders", "content-type;host")
	endpoint.RawQuery = query.Encode()
	canonicalHeaders := "content-type:" + contentType + "\nhost:" + endpoint.Host + "\n"
	canonicalRequest := http.MethodPut + "\n" + endpoint.EscapedPath() + "\n" + endpoint.RawQuery + "\n" + canonicalHeaders + "\ncontent-type;host\nUNSIGNED-PAYLOAD"
	stringToSign := "AWS4-HMAC-SHA256\n" + amzDate + "\n" + dateStamp + "/" + region + "/s3/aws4_request\n" + sha256Hex([]byte(canonicalRequest))
	signature := hex.EncodeToString(hmacSHA256(signingKey(provider.SecretAccessKey, dateStamp, region), []byte(stringToSign)))
	query.Set("X-Amz-Signature", signature)
	endpoint.RawQuery = query.Encode()
	return endpoint.String(), nil
}

func hmacSHA256(key []byte, data []byte) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write(data)
	return mac.Sum(nil)
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func objectURL(provider model.StorageProvider, objectKey string) string {
	if provider.PublicBaseURL == "" {
		return ""
	}
	return strings.TrimRight(provider.PublicBaseURL, "/") + "/" + strings.TrimLeft(objectKey, "/")
}

func normalizeUserStorageProvider(input StorageObjectProviderInput, ctx context.Context) model.StorageProvider {
	owner := "anonymous"
	if user, ok := UserFromContext(ctx); ok && user.ID != "" {
		owner = user.ID
	}
	return normalizeUserStorageProviderForOwner(input, owner)
}

func normalizeUserStorageProviderForOwner(input StorageObjectProviderInput, owner string) model.StorageProvider {
	enabled := true
	if input.Enabled != nil {
		enabled = *input.Enabled
	}
	return normalizeStorageProvider(model.StorageProvider{
		Name:            input.Name,
		Type:            input.Type,
		Endpoint:        input.Endpoint,
		Region:          input.Region,
		Bucket:          input.Bucket,
		AccessKeyID:     input.AccessKeyID,
		SecretAccessKey: input.SecretAccessKey,
		PublicBaseURL:   input.PublicBaseURL,
		PathPrefix:      input.PathPrefix,
		Username:        input.Username,
		Password:        input.Password,
		Weight:          1,
		Enabled:         enabled,
		OwnerUserID:     owner,
	})
}

func userStorageProvidersForOwner(raw string, owner string) []model.StorageProvider {
	inputs := readUserStorageProviders(raw)
	providers := make([]model.StorageProvider, 0, 2)
	if inputs.S3 != nil {
		input := *inputs.S3
		input.Type = model.StorageProviderTypeS3
		providers = append(providers, normalizeUserStorageProviderForOwner(input, owner))
	}
	if inputs.WebDAV != nil {
		input := *inputs.WebDAV
		input.Type = model.StorageProviderTypeWebDAV
		providers = append(providers, normalizeUserStorageProviderForOwner(input, owner))
	}
	return providers
}

func validateUserStorageProviderTypes(providers UserStorageProviders) error {
	s3Enabled := providers.S3 != nil && (providers.S3.Enabled == nil || *providers.S3.Enabled)
	webDAVEnabled := providers.WebDAV != nil && (providers.WebDAV.Enabled == nil || *providers.WebDAV.Enabled)
	if s3Enabled && webDAVEnabled {
		return safeMessageError{message: "S3/R2 与 WebDAV 不能同时启用"}
	}
	return nil
}

func findStorageProviderForObject(object model.StorageObject, providers []model.StorageProvider) (model.StorageProvider, bool) {
	for _, provider := range providers {
		if object.ProviderID != "" && provider.ID == object.ProviderID {
			return provider, true
		}
		if object.Bucket != "" && provider.Bucket == object.Bucket {
			if object.PublicURL == "" || provider.PublicBaseURL == "" || strings.HasPrefix(object.PublicURL, strings.TrimRight(provider.PublicBaseURL, "/")+"/") {
				return provider, true
			}
		}
	}
	return model.StorageProvider{}, false
}

type listBucketResult struct {
	XMLName               xml.Name `xml:"ListBucketResult"`
	IsTruncated           bool     `xml:"IsTruncated"`
	NextContinuationToken string   `xml:"NextContinuationToken"`
	Contents              []struct {
		Size int64 `xml:"Size"`
	} `xml:"Contents"`
}

func extensionForContentType(contentType string) string {
	switch strings.ToLower(strings.Split(contentType, ";")[0]) {
	case "image/jpeg":
		return ".jpg"
	case "image/webp":
		return ".webp"
	case "image/png":
		return ".png"
	default:
		return ".bin"
	}
}
