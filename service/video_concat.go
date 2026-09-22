package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const maxConcatVideos = 20

func ConcatUserVideos(ctx context.Context, storageKeys []string) (UploadedStorageObject, error) {
	user, ok := UserFromContext(ctx)
	if !ok || user.ID == "" {
		return UploadedStorageObject{}, errors.New("请先登录")
	}
	keys := uniqueStorageKeys(storageKeys)
	if len(keys) < 2 {
		return UploadedStorageObject{}, errors.New("至少需要两段视频才能合成")
	}
	if len(keys) > maxConcatVideos {
		return UploadedStorageObject{}, errors.New("一次最多合成 20 段视频")
	}

	dir, err := os.MkdirTemp("", "video-concat-*")
	if err != nil {
		return UploadedStorageObject{}, errors.New("视频合成失败")
	}
	defer os.RemoveAll(dir)

	listPath := filepath.Join(dir, "list.txt")
	list := strings.Builder{}
	for index, key := range keys {
		id := strings.TrimPrefix(strings.TrimSpace(key), "server:")
		if id == "" {
			return UploadedStorageObject{}, errors.New("镜头视频尚未保存，无法合成")
		}
		downloaded, err := DownloadStorageObject(id, "")
		if err != nil {
			log.Printf("concat download failed user=%s object=%s err=%v", user.ID, id, err)
			return UploadedStorageObject{}, errors.New("镜头视频读取失败，无法合成")
		}
		if downloaded.Object.CreatedBy != "" && downloaded.Object.CreatedBy != user.ID {
			downloaded.Stream.Close()
			return UploadedStorageObject{}, errors.New("镜头视频读取失败，无法合成")
		}
		payload, err := io.ReadAll(downloaded.Stream)
		downloaded.Stream.Close()
		if err != nil || len(payload) == 0 {
			return UploadedStorageObject{}, errors.New("镜头视频读取失败，无法合成")
		}
		clipPath := filepath.Join(dir, fmt.Sprintf("%02d.mp4", index))
		if err := os.WriteFile(clipPath, payload, 0644); err != nil {
			return UploadedStorageObject{}, errors.New("视频合成失败")
		}
		list.WriteString("file '" + strings.ReplaceAll(clipPath, "'", `'\''`) + "'\n")
	}
	if err := os.WriteFile(listPath, []byte(list.String()), 0644); err != nil {
		return UploadedStorageObject{}, errors.New("视频合成失败")
	}

	outPath := filepath.Join(dir, "composed.mp4")
	runCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	if err := runFFmpeg(runCtx, "-y", "-f", "concat", "-safe", "0", "-i", listPath, "-c", "copy", outPath); err != nil {
		if err := runFFmpeg(runCtx, "-y", "-f", "concat", "-safe", "0", "-i", listPath, "-c:v", "libx264", "-c:a", "aac", "-movflags", "+faststart", outPath); err != nil {
			return UploadedStorageObject{}, errors.New("视频合成失败")
		}
	}
	data, err := os.ReadFile(outPath)
	if err != nil || len(data) == 0 {
		return UploadedStorageObject{}, errors.New("视频合成失败")
	}
	return UploadStorageObject(ctx, "composed-video.mp4", "video/mp4", data)
}

func uniqueStorageKeys(values []string) []string {
	seen := map[string]struct{}{}
	keys := make([]string, 0, len(values))
	for _, value := range values {
		key := strings.TrimSpace(value)
		if key == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		keys = append(keys, key)
	}
	return keys
}

func runFFmpeg(ctx context.Context, args ...string) error {
	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		log.Printf("ffmpeg failed args=%v err=%v out=%s", args, err, truncateLogText(string(output), 2048))
		return err
	}
	return nil
}
