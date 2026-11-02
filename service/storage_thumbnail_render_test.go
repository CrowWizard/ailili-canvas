package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/CrowWizard/canvas/config"
	"github.com/CrowWizard/canvas/model"
)

func thumbnailPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	frame := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Draw(frame, frame.Bounds(), image.NewUniform(color.RGBA{R: 40, G: 100, B: 180, A: 255}), image.Point{}, draw.Src)
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, frame); err != nil {
		t.Fatal(err)
	}
	return encoded.Bytes()
}

func thumbnailRendererFixture(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg is required for thumbnail decoding")
	}
	previous := config.Cfg
	config.Cfg.AILogDir = filepath.Join(t.TempDir(), "logs", "ai-calls")
	t.Cleanup(func() { config.Cfg = previous })
}

func TestThumbnailRendererPreservesAllSizesAndFirstVideoFrame(t *testing.T) {
	thumbnailRendererFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	videoPath := filepath.Join(t.TempDir(), "source.mp4")
	command := exec.CommandContext(ctx, "ffmpeg", "-nostdin", "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "color=c=blue:s=960x540:r=1", "-t", "1", "-an", "-c:v", "mpeg4", "-movflags", "+faststart", videoPath)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("create video fixture: %v %s", err, output)
	}
	video, err := os.ReadFile(videoPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct {
		name          string
		width, height int
		want          [4]image.Point
		video         bool
	}{
		{"landscape", 1920, 1080, [4]image.Point{{32, 18}, {160, 90}, {640, 360}, {1600, 900}}, false},
		{"portrait", 1080, 1920, [4]image.Point{{18, 32}, {90, 160}, {360, 640}, {900, 1600}}, false},
		{"small", 120, 80, [4]image.Point{{32, 21}, {120, 80}, {120, 80}, {120, 80}}, false},
		{"video-first-frame", 960, 540, [4]image.Point{{32, 18}, {160, 90}, {640, 360}, {960, 540}}, true},
	} {
		t.Run(item.name, func(t *testing.T) {
			var data []byte
			mimeType := "image/png"
			if item.video {
				data, mimeType = video, "video/mp4"
			} else {
				data = thumbnailPNG(t, item.width, item.height)
			}
			object := model.StorageObject{ID: item.name, ObjectKey: item.name, MimeType: mimeType, Bytes: int64(len(data))}
			if err := ensureStorageThumbnails(ctx, object, data); err != nil {
				t.Fatal(err)
			}
			for index, size := range thumbnailSizes {
				file, err := openStorageThumbnail(storageThumbnailPath(object, size))
				if err != nil {
					t.Fatal(err)
				}
				// Decoding immediately also proves a cache open rewinds to byte zero.
				decoded, err := jpeg.Decode(file)
				info, statErr := file.Stat()
				_ = file.Close()
				if err != nil || statErr != nil {
					t.Fatalf("read derivative size=%d: decode=%v stat=%v", size, err, statErr)
				}
				if actual := decoded.Bounds().Size(); actual != item.want[index] {
					t.Fatalf("size=%d dimensions=%v, want %v", size, actual, item.want[index])
				}
				if info.Mode().Perm() != 0600 {
					t.Fatalf("derivative is not private: %v", info.Mode())
				}
			}
			info, err := os.Stat(storageThumbnailDirectory(object))
			if err != nil || info.Mode().Perm() != 0700 {
				t.Fatalf("cache directory is not private: %v %v", info, err)
			}
		})
	}
}

type thumbnailTestTransport func(*http.Request) (*http.Response, error)

func (transport thumbnailTestTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

func TestThumbnailMissingCacheFetchesSourceOnceAndRepairsAllSizes(t *testing.T) {
	thumbnailRendererFixture(t)
	config.Cfg.StorageProvider = "s3"
	config.Cfg.StorageEndpoint = "http://silo:9000"
	config.Cfg.StorageBucket = "isolated-thumbnail-fixture"
	config.Cfg.StorageAccessKey = "fixture-access"
	config.Cfg.StorageSecretKey = "fixture-secret"
	config.Cfg.StoragePathStyle = true
	data := thumbnailPNG(t, 1000, 700)
	var reads atomic.Int32
	previous := serverStorageHTTPClient
	serverStorageHTTPClient = &http.Client{Transport: thumbnailTestTransport(func(request *http.Request) (*http.Response, error) {
		if request.Method != http.MethodGet || request.URL.Path != "/isolated-thumbnail-fixture/fixture.png" {
			t.Error("unexpected source read")
		}
		reads.Add(1)
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(data)), Header: make(http.Header)}, nil
	})}
	t.Cleanup(func() { serverStorageHTTPClient = previous })
	object := model.StorageObject{ID: "one-read", ProviderID: "server-s3", Bucket: config.Cfg.StorageBucket, ObjectKey: "fixture.png", MimeType: "image/png", Bytes: int64(len(data))}
	if err := ensureStorageThumbnails(context.Background(), object, nil); err != nil {
		t.Fatal(err)
	}
	if reads.Load() != 1 || !storageThumbnailsCached(object) {
		t.Fatalf("one source read must publish every size: reads=%d", reads.Load())
	}
	if err := ensureStorageThumbnails(context.Background(), object, nil); err != nil || reads.Load() != 1 {
		t.Fatalf("valid cache fetched original again: reads=%d err=%v", reads.Load(), err)
	}
	if err := os.WriteFile(storageThumbnailPath(object, 640), []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := ensureStorageThumbnails(context.Background(), object, nil); err != nil || reads.Load() != 2 || !storageThumbnailsCached(object) {
		t.Fatalf("corrupt cache was not replaced as a complete set: reads=%d err=%v", reads.Load(), err)
	}
	changed := object
	changed.ObjectKey = "replacement.png"
	if storageThumbnailDirectory(changed) == storageThumbnailDirectory(object) {
		t.Fatal("source identity change reused stale cache")
	}
	// Transport errors may embed the complete presigned URL. Keep only the
	// fixed derivative error and opaque object ID in logs and API status.
	serverStorageHTTPClient = &http.Client{Transport: thumbnailTestTransport(func(request *http.Request) (*http.Response, error) {
		return nil, fmt.Errorf("source request failed: %s", request.URL.String())
	})}
	if err := ensureStorageThumbnails(context.Background(), changed, nil); !errors.Is(err, ErrThumbnailGeneration) {
		t.Fatalf("source failure leaked raw diagnostics: %v", err)
	}
}

func TestThumbnailRendererRejectsInvalidBytesAndAllowsLaterRepair(t *testing.T) {
	thumbnailRendererFixture(t)
	data := []byte("not an image or video")
	object := model.StorageObject{ID: "invalid", ObjectKey: "invalid.png", MimeType: "image/png", Bytes: int64(len(data))}
	if err := ensureStorageThumbnails(context.Background(), object, data); !errors.Is(err, ErrThumbnailGeneration) {
		t.Fatalf("invalid source accepted: %v", err)
	}
	if _, err := os.Stat(storageThumbnailDirectory(object)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("invalid media published cache: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := ensureStorageThumbnails(ctx, object, nil); !errors.Is(err, ErrThumbnailTimeout) {
		t.Fatalf("canceled generation: %v", err)
	}
	valid := thumbnailPNG(t, 600, 400)
	object.Bytes = int64(len(valid))
	if err := ensureStorageThumbnails(context.Background(), object, valid); err != nil || !storageThumbnailsCached(object) {
		t.Fatalf("later regeneration did not recover: %v", err)
	}
}

func TestThumbnailCacheRejectsTruncatedJPEGAndRewindsValidJPEG(t *testing.T) {
	frame := image.NewRGBA(image.Rect(0, 0, 160, 160))
	for y := range 160 {
		for x := range 160 {
			frame.Set(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: uint8(x * y), A: 255})
		}
	}
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, frame, nil); err != nil {
		t.Fatal(err)
	}
	truncated := encoded.Bytes()[:encoded.Len()/2]
	if _, err := jpeg.DecodeConfig(bytes.NewReader(truncated)); err != nil {
		t.Fatalf("fixture must retain a valid JPEG header: %v", err)
	}
	path := filepath.Join(t.TempDir(), "cache.jpg")
	if err := os.WriteFile(path, truncated, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := openStorageThumbnail(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("truncated image with valid config was accepted: %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("corrupt cache was not removed: %v", err)
	}
	if err := os.WriteFile(path, encoded.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	file, err := openStorageThumbnail(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if _, err := jpeg.Decode(file); err != nil {
		t.Fatalf("valid cache was not rewound: %v", err)
	}
}
