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

type ConcatClip struct {
	StorageKey   string `json:"storageKey"`
	SourceNodeID string `json:"sourceNodeId"`
}

func ConcatUserVideos(ctx context.Context, clips []ConcatClip, fileName string) (UploadedStorageObject, error) {
	user, ok := UserFromContext(ctx)
	if !ok || user.ID == "" {
		return UploadedStorageObject{}, errors.New("请先登录")
	}
	if len(clips) < 2 {
		return UploadedStorageObject{}, errors.New("至少需要两段视频才能合成")
	}
	if len(clips) > maxConcatVideos {
		return UploadedStorageObject{}, errors.New("一次最多合成 20 段视频")
	}

	dir, err := os.MkdirTemp("", "video-concat-*")
	if err != nil {
		return UploadedStorageObject{}, errors.New("视频合成失败")
	}
	defer os.RemoveAll(dir)

	listPath := filepath.Join(dir, "list.txt")
	list := strings.Builder{}
	seen := make(map[string]struct{}, len(clips))
	for index, clip := range clips {
		key := strings.TrimSpace(clip.StorageKey)
		id := strings.TrimPrefix(key, "server:")
		if id == "" {
			return UploadedStorageObject{}, fmt.Errorf("来源节点 %s 的视频尚未保存，无法合成", strings.TrimSpace(clip.SourceNodeID))
		}
		if _, exists := seen[id]; exists {
			return UploadedStorageObject{}, errors.New("合成来源不能重复")
		}
		seen[id] = struct{}{}
		downloaded, err := DownloadStorageObject(id, "")
		if err != nil {
			log.Printf("concat download failed user=%s object=%s source=%s err=%v", user.ID, id, clip.SourceNodeID, err)
			return UploadedStorageObject{}, errors.New("镜头视频读取失败，无法合成")
		}
		if downloaded.Object.CreatedBy != "" && downloaded.Object.CreatedBy != user.ID {
			downloaded.Stream.Close()
			return UploadedStorageObject{}, errors.New("镜头视频读取失败，无法合成")
		}
		if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(downloaded.Object.MimeType)), "video/") {
			downloaded.Stream.Close()
			return UploadedStorageObject{}, errors.New("合成来源必须是视频")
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
		list.WriteString("file '" + strings.ReplaceAll(clipPath, "'", `\'\''`) + "'\n")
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
	outputName := filepath.Base(strings.TrimSpace(fileName))
	if outputName == "." || outputName == "" || outputName == "/" {
		outputName = "composed-video.mp4"
	}
	return UploadStorageObject(ctx, outputName, "video/mp4", data)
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
