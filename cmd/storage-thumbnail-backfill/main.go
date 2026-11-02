package main

import (
	"flag"
	"fmt"
	"image"
	"image/jpeg"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"golang.org/x/image/draw"
)

const (
	defaultSourceSize = 160
	defaultTargetSize = 32
	maxJPEGBytes      = 8 << 20
)

type job struct {
	source string
	target string
}

type result struct {
	created int
	skipped int
	failed  int
}

func main() {
	root := flag.String("dir", thumbnailRootFromEnv(), "缩略图缓存根目录")
	sourceSize := flag.Int("source-size", defaultSourceSize, "源缩略图最大边")
	targetSize := flag.Int("target-size", defaultTargetSize, "目标缩略图最大边")
	workers := flag.Int("workers", max(1, runtime.GOMAXPROCS(0)/2), "并发处理数")
	dryRun := flag.Bool("dry-run", false, "只统计，不写入文件")
	flag.Parse()

	if *sourceSize <= 0 || *targetSize <= 0 || *targetSize >= *sourceSize {
		log.Fatal("target-size must be positive and smaller than source-size")
	}
	if *workers < 1 {
		log.Fatal("workers must be positive")
	}

	jobs, err := collectJobs(*root, *sourceSize, *targetSize)
	if err != nil {
		log.Fatal(err)
	}
	if *dryRun {
		fmt.Printf("待处理 %d 个缩略图，目录：%s\n", len(jobs), *root)
		return
	}

	stats := runJobs(jobs, *targetSize, *workers)
	fmt.Printf("低清缩略图回填完成：生成 %d，跳过 %d，失败 %d，目录：%s\n", stats.created, stats.skipped, stats.failed, *root)
	if stats.failed > 0 {
		os.Exit(1)
	}
}

func thumbnailRootFromEnv() string {
	logDir := os.Getenv("AI_LOG_DIR")
	if logDir == "" {
		logDir = filepath.Join("data", "logs", "ai-calls")
	}
	return filepath.Join(filepath.Dir(filepath.Dir(logDir)), "media-thumbnails")
}

func collectJobs(root string, sourceSize, targetSize int) ([]job, error) {
	jobs := make([]job, 0)
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || entry.Name() != fmt.Sprintf("%d.jpg", sourceSize) {
			return nil
		}
		jobs = append(jobs, job{source: path, target: filepath.Join(filepath.Dir(path), fmt.Sprintf("%d.jpg", targetSize))})
		return nil
	})
	if os.IsNotExist(err) {
		return jobs, nil
	}
	return jobs, err
}

func runJobs(jobs []job, targetSize, workers int) result {
	queue := make(chan job)
	var wait sync.WaitGroup
	var mu sync.Mutex
	stats := result{}
	for range workers {
		wait.Add(1)
		go func() {
			defer wait.Done()
			for item := range queue {
				status := processJob(item, targetSize)
				mu.Lock()
				switch status {
				case "created":
					stats.created++
				case "skipped":
					stats.skipped++
				default:
					stats.failed++
					log.Printf("生成失败 source=%s target=%s", item.source, item.target)
				}
				mu.Unlock()
			}
		}()
	}
	for _, item := range jobs {
		queue <- item
	}
	close(queue)
	wait.Wait()
	return stats
}

func processJob(item job, targetSize int) string {
	if fileInfo, err := os.Stat(item.target); err == nil && fileInfo.Mode().IsRegular() && fileInfo.Size() > 0 && fileInfo.Size() <= maxJPEGBytes {
		if validJPEG(item.target) {
			return "skipped"
		}
	}
	input, err := os.Open(item.source)
	if err != nil {
		return "failed"
	}
	defer input.Close()
	source, _, err := image.Decode(input)
	if err != nil {
		return "failed"
	}
	width, height := fitSize(source.Bounds().Dx(), source.Bounds().Dy(), targetSize)
	output := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.CatmullRom.Scale(output, output.Bounds(), source, source.Bounds(), draw.Over, nil)

	temp, err := os.CreateTemp(filepath.Dir(item.target), ".thumbnail-*.jpg")
	if err != nil {
		return "failed"
	}
	tempPath := temp.Name()
	defer os.Remove(tempPath)
	if err = jpeg.Encode(temp, output, &jpeg.Options{Quality: 70}); err != nil {
		_ = temp.Close()
		return "failed"
	}
	if err = temp.Sync(); err != nil {
		_ = temp.Close()
		return "failed"
	}
	if err = temp.Close(); err != nil {
		return "failed"
	}
	if err = os.Chmod(tempPath, 0600); err != nil {
		return "failed"
	}
	if err = os.Rename(tempPath, item.target); err != nil {
		return "failed"
	}
	return "created"
}

func validJPEG(path string) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	_, err = jpeg.DecodeConfig(file)
	return err == nil
}

func fitSize(sourceWidth, sourceHeight, maxEdge int) (int, int) {
	if sourceWidth <= maxEdge && sourceHeight <= maxEdge {
		return sourceWidth, sourceHeight
	}
	if sourceWidth >= sourceHeight {
		return maxEdge, max(1, sourceHeight*maxEdge/sourceWidth)
	}
	return max(1, sourceWidth*maxEdge/sourceHeight), maxEdge
}

func max(left, right int) int {
	if left > right {
		return left
	}
	return right
}
