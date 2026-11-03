package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"gorm.io/gorm"
)

var ErrShowcaseNotFound = errors.New("showcase not found")

type showcaseInputError string

func (e showcaseInputError) Error() string       { return string(e) }
func (e showcaseInputError) SafeMessage() string { return string(e) }

type PublishShowcaseInput struct {
	Price         int    `json:"price"`
	Title         string `json:"title"`
	Description   string `json:"description"`
	Type          string `json:"type"`
	ProjectID     string `json:"projectId"`
	ObjectID      string `json:"objectId"`
	CoverObjectID string `json:"coverObjectId"`
	Width         int    `json:"width,omitempty"`
	Height        int    `json:"height,omitempty"`
}

type ShowcaseDetail struct {
	model.ShowcaseWork
	Project json.RawMessage `json:"project"`
}

func ListShowcase(ctx context.Context, query model.Query) (model.ShowcaseList, error) {
	query.Normalize()
	query.Type = strings.TrimSpace(query.Type)
	query.Keyword = strings.TrimSpace(query.Keyword)
	if query.Type != "" && !showcaseType(query.Type) {
		return model.ShowcaseList{}, showcaseInputError("作品类型仅支持 canvas、image 或 video")
	}
	result, err := repository.ListShowcaseWorks(query)
	if err != nil {
		return model.ShowcaseList{}, err
	}
	if result.Items == nil {
		result.Items = []model.ShowcaseWork{}
	}
	for i := range result.Items {
		result.Items[i] = showcaseWorkURLs(result.Items[i])
	}
	if err := attachShowcaseClones(ctx, result.Items); err != nil { return model.ShowcaseList{}, err }
	return result, nil
}

func GetShowcase(ctx context.Context, id string) (ShowcaseDetail, error) {
	work, err := getShowcaseWork(id)
	if err != nil {
		return ShowcaseDetail{}, err
	}
	items := []model.ShowcaseWork{work}
	if err := attachShowcaseClones(ctx, items); err != nil { return ShowcaseDetail{}, err }
	return showcaseDetail(items[0])
}

func attachShowcaseClones(ctx context.Context, works []model.ShowcaseWork) error {
    user, ok := UserFromContext(ctx)
    if !ok { return nil }
    ids := make([]string, 0, len(works))
    for _, work := range works { ids = append(ids, work.ID) }
    clones, err := repository.ListShowcaseClones(user.ID, ids)
    if err != nil { return err }
    byWork := map[string]model.ShowcaseClone{}
    for _, clone := range clones { byWork[clone.WorkID] = clone }
    for i := range works {
        works[i].ClonedProjectID = byWork[works[i].ID].ProjectID
        works[i].ClonedLogID = byWork[works[i].ID].LogID
    }
    return nil
}

func PublishShowcase(ctx context.Context, input PublishShowcaseInput) (ShowcaseDetail, error) {
	user, err := showcaseUser(ctx)
	if err != nil {
		return ShowcaseDetail{}, err
	}
	input.Title = strings.TrimSpace(input.Title)
	if input.Price < 0 || input.Price > 2147483647 { return ShowcaseDetail{}, showcaseInputError("点券价格必须是 0 到 2147483647 的整数") }
	input.Description = strings.TrimSpace(input.Description)
	input.Type = strings.TrimSpace(input.Type)
	input.ProjectID = strings.TrimSpace(input.ProjectID)
	input.ObjectID = strings.TrimSpace(input.ObjectID)
	input.CoverObjectID = strings.TrimSpace(input.CoverObjectID)
	if input.Title == "" || utf8.RuneCountInString(input.Title) > 120 {
		return ShowcaseDetail{}, showcaseInputError("请填写不超过 120 字的作品标题")
	}
	if utf8.RuneCountInString(input.Description) > 4000 {
		return ShowcaseDetail{}, showcaseInputError("作品说明不能超过 4000 字")
	}
	if !showcaseType(input.Type) {
		return ShowcaseDetail{}, showcaseInputError("作品类型仅支持 canvas、image 或 video")
	}

	workID := newID("showcase")
	now := time.Now().UTC().Format(time.RFC3339Nano)
	objects := map[string]model.StorageObject{}
	resolve := func(value, kind string) (model.StorageObject, error) {
		id, err := showcaseMediaID(value)
		if err != nil {
			return model.StorageObject{}, err
		}
		if object, ok := objects[id]; ok {
			if !showcaseMIMEKind(object.MimeType, kind) {
				return model.StorageObject{}, showcaseInputError("媒体类型与节点不匹配，请重新选择正确的媒体")
			}
			return object, nil
		}
		object, err := repository.GetStorageObject(id)
		if err != nil || object.CreatedBy != user.ID {
			return model.StorageObject{}, ErrMediaForbidden
		}
		if err := validShowcaseObject(object, kind); err != nil {
			return model.StorageObject{}, err
		}
		object.MimeType, _, _ = mime.ParseMediaType(object.MimeType)
		object.MimeType = strings.ToLower(object.MimeType)
		objects[id] = object
		return object, nil
	}
	var source json.RawMessage
	mediaID := ""
	if input.Type == "canvas" {
		if input.ProjectID == "" || input.ObjectID != "" {
			return ShowcaseDetail{}, showcaseInputError("画布作品需要选择已保存的自己的画布项目")
		}
		project, err := repository.GetOwnLiveCanvasProject(user.ID, input.ProjectID)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ShowcaseDetail{}, showcaseInputError("画布不存在或不属于当前账号，请先保存画布")
		}
		if err != nil {
			return ShowcaseDetail{}, err
		}
		flow, err := repository.GetUserFlow(user.ID, project.ID)
		if err != nil {
			return ShowcaseDetail{}, err
		}
		source, err = composeCanvasProject(project, flow)
		if err != nil {
			return ShowcaseDetail{}, err
		}
	} else {
		if input.ObjectID == "" || input.ProjectID != "" {
			return ShowcaseDetail{}, showcaseInputError("图片或视频作品需要选择自己的服务器媒体文件")
		}
		object, err := resolve("server:"+input.ObjectID, input.Type)
		if err != nil {
			return ShowcaseDetail{}, err
		}
		mediaID = object.ID
		width, height := object.Width, object.Height
		if input.Width != 0 || input.Height != 0 {
			if input.Width < 1 || input.Height < 1 || input.Width > 65536 || input.Height > 65536 {
				return ShowcaseDetail{}, showcaseInputError("媒体宽高需要是 1 到 65536 的整数，请重新选择文件")
			}
			if width <= 0 || height <= 0 {
				width, height = input.Width, input.Height
			}
		}
		if width <= 0 || height <= 0 {
			return ShowcaseDetail{}, showcaseInputError("无法读取媒体原始尺寸，请重新选择文件并提交 width、height 后发布")
		}
		object.Width, object.Height = width, height
		objects[object.ID] = object
		source, err = json.Marshal(map[string]any{"nodes": []any{map[string]any{"id": "media", "type": input.Type, "title": input.Title, "position": map[string]any{"x": 0, "y": 0}, "width": width, "height": height, "metadata": map[string]any{"storageKey": "server:" + object.ID}}}, "connections": []any{}})
		if err != nil {
			return ShowcaseDetail{}, err
		}
	}
	snapshot, err := sanitizeShowcaseProject(source, workID, input.Title, now, resolve)
	if err != nil {
		return ShowcaseDetail{}, err
	}
	coverID := ""
	if input.CoverObjectID != "" {
		cover, err := resolve("server:"+input.CoverObjectID, "image")
		if err != nil {
			return ShowcaseDetail{}, err
		}
		coverID = cover.ID
	} else {
		coverID = firstShowcaseImage(snapshot)
	}
	copies, remap, err := copyShowcaseObjects(ctx, user.ID, objects, "showcase/"+workID, now)
	if err != nil {
		return ShowcaseDetail{}, err
	}
	committed := false
	defer func() {
		if !committed {
			discardShowcaseCopies(ctx, copies)
		}
	}()
	remapShowcaseMedia(snapshot, remap, false, "")
	raw, err := json.Marshal(snapshot)
	if err != nil {
		return ShowcaseDetail{}, err
	}
	author := strings.TrimSpace(user.DisplayName)
	if author == "" {
		author = user.Username
	}
	work := model.ShowcaseWork{ID: workID, OwnerUserID: user.ID, AuthorName: author, Title: input.Title, Description: input.Description, Type: input.Type, CreatedAt: now, UpdatedAt: now, SnapshotJSON: string(raw), CoverObjectID: remap[coverID], MediaObjectID: remap[mediaID]}
	files := make([]model.ShowcaseFile, 0, len(copies))
	work.Price = input.Price
	for _, object := range copies {
		files = append(files, model.ShowcaseFile{WorkID: work.ID, ObjectID: object.ID, OwnerUserID: user.ID})
	}
	if err := repository.CreateShowcaseWork(work, copies, files, newStorageThumbnailJobs(copies)); err != nil {
		return ShowcaseDetail{}, err
	}
	committed = true
	wakeStorageThumbnailWorkers()
	return showcaseDetail(work)
}

func CloneShowcase(ctx context.Context, id string) (json.RawMessage, error) {
	user, err := showcaseUser(ctx)
	if err != nil {
		return nil, err
	}
	work, err := getShowcaseWork(id)
	if err != nil {
		return nil, err
	}
	clone, err := repository.GetShowcaseClone(user.ID, work.ID)
	if err == nil { return existingShowcaseClone(user.ID, clone, work.Type) }
	if !errors.Is(err, gorm.ErrRecordNotFound) { return nil, err }
	files, err := repository.ListShowcaseFiles(work.ID)
	if err != nil {
		return nil, err
	}
	objects := make(map[string]model.StorageObject, len(files))
	for _, file := range files {
		object, err := repository.GetStorageObject(file.ObjectID)
		if err != nil {
			return nil, err
		}
		if err := validShowcaseObject(object, ""); err != nil {
			return nil, err
		}
		objects[object.ID] = object
	}
	var snapshot map[string]any
	if json.Unmarshal([]byte(work.SnapshotJSON), &snapshot) != nil {
		return nil, errors.New("invalid stored showcase snapshot")
	}
	projectID := newID("project")
	now := time.Now().UTC().Format(time.RFC3339Nano)
	copies, remap, err := copyShowcaseObjects(ctx, user.ID, objects, "users/"+user.ID+"/clones/"+projectID, now)
	if err != nil {
		return nil, err
	}
	committed := false
	defer func() {
		if !committed {
			discardShowcaseCopies(ctx, copies)
		}
	}()
	remapShowcaseMedia(snapshot, remap, false, "")
	snapshot["id"] = projectID
	snapshot["title"] = work.Title
	snapshot["createdAt"], snapshot["updatedAt"] = now, now
	delete(snapshot, "flowId")
	delete(snapshot, "flowRevision")
	raw, err := json.Marshal(snapshot)
	if err != nil {
		return nil, err
	}
    project := model.CanvasProject{ID: projectID, UserID: user.ID, CreatedAt: now}
    var flow model.Flow
    var history json.RawMessage
    if work.Type == "canvas" {
        project, flow, _, err = splitCanvasProject(raw, user.ID)
        if err != nil { return nil, err }
        flow.Revision = 1
    } else {
        object, ok := objects[work.MediaObjectID]
        if !ok || remap[object.ID] == "" { return nil, errors.New("missing showcase media") }
        object.ID = remap[object.ID]
        history, err = showcaseWorkbenchPayload(work, projectID, object, now)
        if err != nil { return nil, err }
    }
	confirmedID, err := repository.CreateShowcasePurchase(work.ID, project, flow, copies, collectServerStorageObjectIDs(raw), newStorageThumbnailJobs(copies), history)
	if errors.Is(err, repository.ErrBillingInsufficientCredits) { return nil, showcaseInputError("可用点券不足，请充值后重试") }
	if errors.Is(err, repository.ErrShowcaseUnavailable) { return nil, showcaseInputError("作品或收款账号当前不可用") }
	if errors.Is(err, gorm.ErrRecordNotFound) { return nil, ErrShowcaseNotFound }
	if err != nil { return nil, err }
	if confirmedID != project.ID {
        return existingShowcaseClone(user.ID,
            model.ShowcaseClone{ProjectID: confirmedID, LogID: confirmedID}, work.Type)
    }
	committed = true
	wakeStorageThumbnailWorkers()
    if work.Type != "canvas" { return history, nil }
	return composeCanvasProject(project, flow)
}

func existingShowcaseProject(userID, projectID string) (json.RawMessage, error) {
    project, err := repository.GetOwnLiveCanvasProject(userID, projectID)
    if errors.Is(err, gorm.ErrRecordNotFound) { return nil, showcaseInputError("已克隆的画布已删除，不会再次扣款") }
    if err != nil { return nil, err }
    flow, err := repository.GetUserFlow(userID, projectID)
    if err != nil { return nil, err }
    return composeCanvasProject(project, flow)
}

func DeleteShowcase(ctx context.Context, id string) error {
	user, err := showcaseUser(ctx)
	if err != nil {
		return err
	}
	work, err := repository.GetShowcaseWorkForDelete(strings.TrimSpace(id))
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrShowcaseNotFound
	}
	if err != nil {
		return err
	}
	if work.OwnerUserID != user.ID && user.Role != model.UserRoleAdmin {
		return ErrMediaForbidden
	}
	files, err := repository.ListShowcaseFiles(work.ID)
	if err != nil {
		return err
	}
	if err := repository.DeleteShowcaseWork(work.ID); err != nil {
		return err
	}
	// Revoke membership first. No storage failure can leave the work publicly readable.
	var cleanupError error
	for _, file := range files {
		object, err := repository.GetStorageObject(file.ObjectID)
		if err == nil {
			err = deleteShowcaseCopy(ctx, object)
		}
		if err != nil && cleanupError == nil {
			cleanupError = err
		}
	}
	return cleanupError
}

// ShowcaseContentRedirect never authorizes generic private media or storage_refs.
func ShowcaseContentRedirect(ctx context.Context, workID, objectID, method string) (model.StorageObject, string, error) {
	if method != http.MethodGet && method != http.MethodHead {
		return model.StorageObject{}, "", ErrMediaForbidden
	}
	object, err := showcaseObject(workID, objectID)
	if err != nil {
		return model.StorageObject{}, "", err
	}
	signed, err := presignInternalS3Read(ctx, serverStorageProvider(), object.ObjectKey, method, time.Minute)
	if err != nil {
		return model.StorageObject{}, "", err
	}
	redirect, err := internalStorageRedirect(signed)
	return object, redirect, err
}

// ShowcaseThumbnail only serves derivatives belonging to an active published work.
func ShowcaseThumbnail(ctx context.Context, workID, objectID, method string, size int) (*os.File, error) {
	if method != http.MethodGet && method != http.MethodHead {
		return nil, ErrMediaForbidden
	}
	if !validThumbnailSize(size) {
		return nil, ErrThumbnailSize
	}
	object, err := showcaseObject(workID, objectID)
	if err != nil {
		return nil, err
	}
	if object.Direct || !supportsStorageThumbnails(object) {
		return nil, ErrThumbnailUnsupported
	}
	file, err := openStorageThumbnail(storageThumbnailPath(object, size))
	if err == nil || !errors.Is(err, os.ErrNotExist) {
		return file, err
	}
	var status string
	if method == http.MethodGet {
		job, err := repository.EnqueueStorageThumbnailJob(ctx, *newStorageThumbnailJob(object), true)
		if err != nil {
			return nil, err
		}
		status = job.Status
		wakeStorageThumbnailWorkers()
	} else {
		statuses, err := repository.StorageThumbnailStatuses([]string{objectID})
		if err != nil {
			return nil, err
		}
		status = statuses[objectID]
	}
	if status == model.StorageThumbnailFailed {
		return nil, ErrThumbnailGeneration
	}
	return nil, ErrThumbnailMissing
}

func showcaseObject(workID, objectID string) (model.StorageObject, error) {
	if _, err := getShowcaseWork(workID); err != nil {
		return model.StorageObject{}, err
	}
	member, err := repository.ShowcaseFileExists(workID, objectID)
	if err != nil {
		return model.StorageObject{}, err
	}
	if !member {
		return model.StorageObject{}, ErrShowcaseNotFound
	}
	object, err := repository.GetStorageObject(objectID)
	if err != nil || validShowcaseObject(object, "") != nil {
		return model.StorageObject{}, ErrShowcaseNotFound
	}
	return object, nil
}

func showcaseUser(ctx context.Context) (model.AuthUser, error) {
	user, ok := UserFromContext(ctx)
	if !ok || user.ID == "" {
		return model.AuthUser{}, ErrMediaAuthentication
	}
	return activeMediaUser(user.ID)
}

func showcaseType(value string) bool {
	return value == "canvas" || value == "image" || value == "video"
}

func getShowcaseWork(id string) (model.ShowcaseWork, error) {
	work, err := repository.GetShowcaseWork(strings.TrimSpace(id))
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.ShowcaseWork{}, ErrShowcaseNotFound
	}
	return work, err
}

func showcaseFileURL(workID, objectID string) string {
	if objectID == "" {
		return ""
	}
	return "/api/showcase/" + url.PathEscape(workID) + "/files/" + url.PathEscape(objectID) + "/content"
}

func showcaseWorkURLs(work model.ShowcaseWork) model.ShowcaseWork {
	work.CoverURL = showcaseFileURL(work.ID, work.CoverObjectID)
	work.MediaURL = showcaseFileURL(work.ID, work.MediaObjectID)
	return work
}

func showcaseDetail(work model.ShowcaseWork) (ShowcaseDetail, error) {
	var snapshot map[string]any
	if json.Unmarshal([]byte(work.SnapshotJSON), &snapshot) != nil {
		return ShowcaseDetail{}, errors.New("invalid stored showcase snapshot")
	}
	remapShowcaseMedia(snapshot, nil, true, work.ID)
	if work.Price > 0 { hideShowcasePrompts(snapshot) }
	raw, err := json.Marshal(snapshot)
	return ShowcaseDetail{ShowcaseWork: showcaseWorkURLs(work), Project: raw}, err
}

func showcaseMediaID(value string) (string, error) {
	value = strings.TrimSpace(value)
	if id := serverStorageObjectID(value); id != "" {
		return id, nil
	}
	id, own, err := storageMediaObjectID(value)
	if err != nil {
		return "", err
	}
	if own && id != "" {
		return id, nil
	}
	return "", showcaseInputError("作品包含本地、临时或外部媒体，请先将媒体上传到当前账号的服务器存储后再发布")
}

func showcaseMIMEKind(raw, kind string) bool {
	contentType, _, err := mime.ParseMediaType(raw)
	if err != nil {
		return false
	}
	var actual string
	switch strings.ToLower(contentType) {
	case "image/png", "image/jpeg", "image/webp", "image/gif", "image/avif", "image/bmp":
		actual = "image"
	case "video/mp4", "video/webm", "video/quicktime", "video/x-m4v", "video/ogg":
		actual = "video"
	case "audio/mpeg", "audio/mp4", "audio/wav", "audio/x-wav", "audio/webm", "audio/ogg", "audio/aac", "audio/flac", "audio/x-flac":
		actual = "audio"
	default:
		return false
	}
	return kind == "" || kind == actual
}

func validShowcaseObject(object model.StorageObject, kind string) error {
	provider := serverStorageProvider()
	if object.DeletedAt != "" || object.Direct || object.ProviderID != provider.ID || object.Bucket != provider.Bucket || object.ObjectKey == "" {
		return showcaseInputError("仅支持当前服务器存储中未删除的媒体，请重新上传后发布")
	}
	if !showcaseMIMEKind(object.MimeType, kind) {
		return showcaseInputError("作品只支持安全的位图图片、音频和视频，不支持 SVG、HTML、文档或类型不匹配的文件")
	}
	return nil
}

func showcaseS3Client(provider model.StorageProvider) *s3.Client {
	return s3.NewFromConfig(aws.Config{Region: storageRegion(provider), Credentials: credentials.NewStaticCredentialsProvider(provider.AccessKeyID, provider.SecretAccessKey, "")}, func(options *s3.Options) {
		options.BaseEndpoint = aws.String(strings.TrimRight(provider.Endpoint, "/"))
		options.UsePathStyle = provider.UsePathStyle
	})
}

// CopyObject is server-side and replaces all source metadata; credentials and source
// provenance are never persisted in publication or clone objects.
func copyShowcaseObjects(ctx context.Context, owner string, source map[string]model.StorageObject, prefix, now string) ([]model.StorageObject, map[string]string, error) {
	copies := make([]model.StorageObject, 0, len(source))
	remap := make(map[string]string, len(source))
	if len(source) == 0 {
		return copies, remap, nil
	}
	provider := serverStorageProvider()
	if !storageProviderConfigured(provider) {
		return nil, nil, showcaseInputError("服务器对象存储尚未配置，无法复制作品媒体")
	}
	client := showcaseS3Client(provider)
	for id, object := range source {
		if err := validShowcaseObject(object, ""); err != nil {
			discardShowcaseCopies(ctx, copies)
			return nil, nil, err
		}
		object.MimeType, _, _ = mime.ParseMediaType(object.MimeType)
		object.MimeType = strings.ToLower(object.MimeType)
		copyID := newID("file")
		key := prefix + "/" + copyID + extensionForContentType(object.MimeType)
		copySource := (&url.URL{Path: provider.Bucket + "/" + object.ObjectKey}).EscapedPath()
		_, err := client.CopyObject(ctx, &s3.CopyObjectInput{Bucket: aws.String(provider.Bucket), Key: aws.String(key), CopySource: aws.String(copySource), MetadataDirective: types.MetadataDirectiveReplace, TaggingDirective: types.TaggingDirectiveReplace, ContentType: aws.String(object.MimeType), ContentDisposition: aws.String("inline"), Metadata: map[string]string{}})
		if err != nil {
			discardShowcaseCopies(ctx, copies)
			return nil, nil, fmt.Errorf("copying showcase media: %w", err)
		}
		copy := model.StorageObject{ID: copyID, ProviderID: provider.ID, Bucket: provider.Bucket, ObjectKey: key, MimeType: object.MimeType, Bytes: object.Bytes, Width: object.Width, Height: object.Height, SHA256: object.SHA256, CreatedBy: owner, CreatedAt: now}
		copies = append(copies, copy)
		if err := validateShowcaseCopyBytes(ctx, client, copy); err != nil {
			discardShowcaseCopies(ctx, copies)
			return nil, nil, err
		}
		remap[id] = copyID
	}
	return copies, remap, nil
}

func discardShowcaseCopies(ctx context.Context, objects []model.StorageObject) {
	if len(objects) == 0 {
		return
	}
	cleanup := context.WithoutCancel(ctx)
	client := showcaseS3Client(serverStorageProvider())
	for _, object := range objects {
		_, _ = client.DeleteObject(cleanup, &s3.DeleteObjectInput{Bucket: aws.String(object.Bucket), Key: aws.String(object.ObjectKey)})
	}
}

func deleteShowcaseCopy(ctx context.Context, object model.StorageObject) error {
	if _, err := showcaseS3Client(serverStorageProvider()).DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: aws.String(object.Bucket), Key: aws.String(object.ObjectKey)}); err != nil {
		return err
	}
	return repository.DeleteStorageObjectRecord(object.ID)
}
