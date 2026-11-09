package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/jpeg"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/CrowWizard/canvas/config"
	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
)

const (
	thumbnailTimeout  = 20 * time.Second
	thumbnailMaxBytes = 8 << 20
	// Exclude playlists and image2, which can cause additional URL/file reads.
	thumbnailInputFormats = "mov,matroska,webm,avi,mpegts,mpeg,ogg,flv,png_pipe,jpeg_pipe,webp_pipe,bmp_pipe,tiff_pipe,gif,apng,avif"
)

var thumbnailSizes = [...]int{32, 160, 640, 1600}

var (
	ErrThumbnailSize        = errors.New("thumbnail size must be 32, 160, 640 or 1600")
	ErrThumbnailMissing     = errors.New("thumbnail not cached")
	ErrThumbnailUnsupported = errors.New("thumbnail media type unsupported")
	ErrThumbnailTimeout     = errors.New("thumbnail generation timed out")
	ErrThumbnailGeneration  = errors.New("thumbnail generation failed")
)

// StorageObjectThumbnail validates the session, original ACL and browser ticket
// on every request, including cache hits. All sizes reuse the original ticket.
func StorageObjectThumbnail(ctx context.Context, id, ticket, method string, size int) (*os.File, error) {
	if method != http.MethodGet && method != http.MethodHead {
		return nil, ErrMediaForbidden
	}
	if !validThumbnailSize(size) {
		return nil, ErrThumbnailSize
	}
	object, _, err := authorizedStorageObjectTicket(ctx, id, MediaPurposeBrowser, ticket, time.Now())
	if err != nil {
		return nil, err
	}
	if object.Direct || !supportsStorageThumbnails(object) {
		return nil, ErrThumbnailUnsupported
	}
	path := storageThumbnailPath(object, size)
	file, err := openStorageThumbnail(path)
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
		statuses, err := repository.StorageThumbnailStatuses([]string{id})
		if err != nil {
			return nil, err
		}
		status = statuses[id]
	}
	if status == model.StorageThumbnailFailed {
		return nil, ErrThumbnailGeneration
	}
	return nil, ErrThumbnailMissing
}

func validThumbnailSize(size int) bool {
	return size == 32 || size == 160 || size == 640 || size == 1600
}

func supportsStorageThumbnails(object model.StorageObject) bool {
	return strings.HasPrefix(object.MimeType, "image/") || strings.HasPrefix(object.MimeType, "video/")
}

func storageThumbnailDirectory(object model.StorageObject) string {
	logDir := strings.TrimSpace(config.Cfg.AILogDir)
	if logDir == "" {
		logDir = filepath.Join("data", "logs", "ai-calls")
	}
	// AI_LOG_DIR is <app-data>/logs/ai-calls in both deployment layouts.
	dir := filepath.Join(filepath.Dir(filepath.Dir(logDir)), "media-thumbnails")
	identity := []any{"jpeg-sizes-v2", serverStorageProvider().Endpoint, object.ProviderID, object.Bucket, object.SHA256, object.Bytes, object.MimeType}
	if object.SHA256 == "" {
		// Presigned objects have immutable, unique keys rather than a known hash.
		identity = append(identity, object.ID, object.ObjectKey, object.CreatedAt)
	}
	encoded, _ := json.Marshal(identity)
	return filepath.Join(dir, sha256Hex(encoded))
}

func storageThumbnailPath(object model.StorageObject, size int) string {
	return filepath.Join(storageThumbnailDirectory(object), fmt.Sprintf("%d.jpg", size))
}

func openStorageThumbnail(path string) (*os.File, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	info, statErr := file.Stat()
	if statErr == nil && info.Mode().IsRegular() && info.Size() > 0 && info.Size() <= thumbnailMaxBytes {
		configuration, decodeErr := jpeg.DecodeConfig(file)
		if decodeErr == nil && configuration.Width > 0 && configuration.Height > 0 && configuration.Width <= 1600 && configuration.Height <= 1600 {
			if _, err = file.Seek(0, io.SeekStart); err == nil {
				// A valid header alone does not prove the cached image is complete.
				if _, err = jpeg.Decode(file); err == nil {
					if _, err = file.Seek(0, io.SeekStart); err == nil {
						return file, nil
					}
				}
			}
		}
	}
	_ = file.Close()
	_ = os.Remove(path)
	return nil, os.ErrNotExist
}

func storageThumbnailsCached(object model.StorageObject) bool {
	for _, size := range thumbnailSizes {
		file, err := openStorageThumbnail(storageThumbnailPath(object, size))
		if err != nil {
			return false
		}
		_ = file.Close()
	}
	return true
}

func ensureStorageThumbnails(ctx context.Context, object model.StorageObject, data []byte) error {
	if ctx.Err() != nil {
		return ErrThumbnailTimeout
	}
	if storageThumbnailsCached(object) {
		return nil
	}
	return generateStorageThumbnails(ctx, object, data)
}

// Original persistence is final; this path only reports/enqueues durable work, never decodes media.
func completeUploadedStorageObject(ctx context.Context, object model.StorageObject) (UploadedStorageObject, error) {
	result, err := uploadedStorageObject(ctx, object)
	if err != nil {
		return result, err
	}
	result.DurationMs = object.DurationMs
	if job := newStorageThumbnailJob(object); job != nil {
		statuses, queueErr := repository.StorageThumbnailStatuses([]string{object.ID})
		result.ThumbnailStatus = statuses[object.ID]
		if queueErr == nil && result.ThumbnailStatus == "" {
			var saved model.StorageThumbnailJob
			saved, queueErr = repository.EnqueueStorageThumbnailJob(ctx, *job, false)
			result.ThumbnailStatus = saved.Status
		}
		if queueErr != nil {
			result.ThumbnailStatus = model.StorageThumbnailFailed
			log.Printf("storage thumbnail enqueue failed object_id=%s", object.ID)
		}
		wakeStorageThumbnailWorkers()
	}
	return result, nil
}

func generateStorageThumbnails(ctx context.Context, object model.StorageObject, data []byte) error {
	dir := storageThumbnailDirectory(object)
	if err := os.MkdirAll(filepath.Dir(dir), 0700); err != nil {
		return ErrThumbnailGeneration
	}
	stage, err := os.MkdirTemp(filepath.Dir(dir), ".thumbnails-*")
	if err != nil {
		return ErrThumbnailGeneration
	}
	defer os.RemoveAll(stage)
	source, err := os.CreateTemp(stage, ".source-*")
	if err != nil {
		return ErrThumbnailGeneration
	}
	defer source.Close()
	var reader io.Reader = bytes.NewReader(data)
	if data == nil {
		signed, err := presignInternalS3Read(ctx, serverStorageProvider(), object.ObjectKey, http.MethodGet, time.Minute)
		if err != nil {
			return thumbnailGenerationError(ctx)
		}
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, signed, nil)
		if err != nil {
			return thumbnailGenerationError(ctx)
		}
		response, err := serverStorageHTTPClient.Do(request)
		if err != nil {
			return thumbnailGenerationError(ctx)
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusOK {
			return ErrThumbnailGeneration
		}
		reader = response.Body
	}
	copied, err := io.Copy(source, io.LimitReader(reader, object.Bytes+1))
	if err != nil || copied != object.Bytes {
		return thumbnailGenerationError(ctx)
	}
	if err := source.Close(); err != nil {
		return ErrThumbnailGeneration
	}
	if err := renderStorageThumbnails(ctx, source.Name(), stage); err != nil {
		return err
	}
	if err := os.Remove(source.Name()); err != nil {
		return ErrThumbnailGeneration
	}
	if ctx.Err() != nil {
		return ErrThumbnailTimeout
	}
	// Readers only see a complete, validated three-size set. An incomplete old
	// directory is discarded only after replacement is ready.
	if err := os.RemoveAll(dir); err != nil {
		return ErrThumbnailGeneration
	}
	if err := os.Rename(stage, dir); err != nil {
		return ErrThumbnailGeneration
	}
	return nil
}

func thumbnailGenerationError(ctx context.Context) error {
	if ctx.Err() != nil {
		return ErrThumbnailTimeout
	}
	return ErrThumbnailGeneration
}

func renderStorageThumbnails(ctx context.Context, source, dir string) error {
	args := []string{"-nostdin", "-hide_banner", "-loglevel", "error", "-threads", "1", "-filter_complex_threads", "1", "-protocol_whitelist", "file", "-format_whitelist", thumbnailInputFormats, "-i", source}
	filters := "[0:v:0]split=4[tiny][small][medium][large]"
	for index, size := range thumbnailSizes {
		label := [...]string{"tiny", "small", "medium", "large"}[index]
		filters += fmt.Sprintf(";[%s]scale=w='max(1,round(iw*sar*min(1,min(%d/(iw*sar),%d/ih))))':h='max(1,round(ih*min(1,min(%d/(iw*sar),%d/ih))))',setsar=1[out%d]", label, size, size, size, size, size)
	}
	args = append(args, "-filter_complex", filters)
	for _, size := range thumbnailSizes {
		args = append(args, "-map", fmt.Sprintf("[out%d]", size), "-an", "-sn", "-dn", "-frames:v", "1", "-threads", "1", "-c:v", "mjpeg", "-pix_fmt", "yuvj444p", "-q:v", "3", "-f", "image2", "-update", "1", filepath.Join(dir, fmt.Sprintf("%d.jpg", size)))
	}
	command := exec.CommandContext(ctx, "ffmpeg", args...)
	// Never expose ffmpeg diagnostics, source URLs, signed queries or paths.
	if err := command.Run(); err != nil {
		return thumbnailGenerationError(ctx)
	}
	for _, size := range thumbnailSizes {
		path := filepath.Join(dir, fmt.Sprintf("%d.jpg", size))
		file, err := openStorageThumbnail(path)
		if err != nil {
			return ErrThumbnailGeneration
		}
		configuration, err := jpeg.DecodeConfig(file)
		_ = file.Close()
		if err != nil || configuration.Width > size || configuration.Height > size {
			return ErrThumbnailGeneration
		}
		file, err = os.OpenFile(path, os.O_RDWR, 0600)
		if err != nil {
			return ErrThumbnailGeneration
		}
		if err = file.Chmod(0600); err == nil {
			err = file.Sync()
		}
		closeErr := file.Close()
		if err != nil || closeErr != nil {
			return ErrThumbnailGeneration
		}
	}
	if ctx.Err() != nil {
		return ErrThumbnailTimeout
	}
	return nil
}
