package service

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestExtractAudioWAV(t *testing.T) {
	for _, binary := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(binary); err != nil {
			t.Skipf("%s is required for media extraction coverage", binary)
		}
	}
	for _, withAudio := range []bool{true, false} {
		name := "without_audio"
		if withAudio {
			name = "with_audio"
		}
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			dir := t.TempDir()
			videoPath := filepath.Join(dir, "video.mp4")
			args := []string{"-nostdin", "-v", "error", "-f", "lavfi", "-i", "color=c=blue:s=32x32:r=10:d=1"}
			if withAudio {
				args = append(args, "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=44100:duration=1", "-c:a", "aac")
			}
			args = append(args, "-c:v", "mpeg4", "-t", "1", videoPath)
			if output, err := exec.CommandContext(ctx, "ffmpeg", args...).CombinedOutput(); err != nil {
				t.Fatalf("create MP4: %v: %s", err, output)
			}
			video, err := os.Open(videoPath)
			if err != nil {
				t.Fatal(err)
			}
			defer video.Close()
			data, durationMs, err := ExtractAudioWAV(ctx, video)
			if !withAudio {
				if err == nil || err.Error() != "视频没有可用音轨" {
					t.Fatalf("expected explicit missing-track error, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if durationMs < 900 || durationMs > 1100 {
				t.Fatalf("unexpected duration: %d ms", durationMs)
			}
			audioPath := filepath.Join(dir, "extracted.wav")
			if err := os.WriteFile(audioPath, data, 0600); err != nil {
				t.Fatal(err)
			}
			output, err := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-show_entries", "stream=codec_type,codec_name", "-of", "json", audioPath).Output()
			if err != nil {
				t.Fatal(err)
			}
			var info struct {
				Streams []struct {
					CodecType string `json:"codec_type"`
					CodecName string `json:"codec_name"`
				} `json:"streams"`
			}
			if err := json.Unmarshal(output, &info); err != nil {
				t.Fatal(err)
			}
			if len(info.Streams) != 1 || info.Streams[0].CodecType != "audio" || info.Streams[0].CodecName != "pcm_s16le" {
				t.Fatalf("unexpected extracted streams: %s", output)
			}
			if output, err := exec.CommandContext(ctx, "ffmpeg", "-nostdin", "-v", "error", "-i", audioPath, "-f", "null", "-").CombinedOutput(); err != nil {
				t.Fatalf("decode extracted audio: %v: %s", err, output)
			}
		})
	}
}
