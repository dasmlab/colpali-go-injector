package render

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const (
	shortSeconds = 8
	shortCap     = 8
	longEvery    = 10
	longCap      = 32
)

// sampleBudget is one frame a second, at most eight, for a file of eight
// seconds or less. A longer file is one frame every ten seconds, at most 32.
func sampleBudget(duration float64) (fps string, cap int, intervalMS int) {
	if duration <= shortSeconds {
		return "1", shortCap, 1000
	}
	return "1/10:round=up", longCap, longEvery * 1000
}

// Sample extracts frames from an MP4 under the 0.0.4 budget and, when the
// file has an audio track, a 16 kHz mono WAV.
func Sample(ctx context.Context, path, outDir string) ([]Page, string, error) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return nil, "", fmt.Errorf("ffmpeg is not in the injector image")
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		return nil, "", fmt.Errorf("ffprobe is not in the injector image")
	}
	if err := os.MkdirAll(outDir, 0o775); err != nil {
		return nil, "", err
	}
	duration, err := probeDuration(ctx, path)
	if err != nil {
		return nil, "", err
	}
	fps, cap, intervalMS := sampleBudget(duration)
	if duration > shortSeconds && duration > float64(longEvery*longCap) {
		fmt.Printf("frame cap fired: embedding %d frames, one every %d seconds\n", cap, longEvery)
	} else if duration > shortSeconds {
		fmt.Printf("sampling one frame every %d seconds, at most %d\n", longEvery, cap)
	} else if duration > float64(cap) {
		fmt.Printf("frame cap fired: embedding the first %d seconds\n", cap)
	}
	stale, err := filepath.Glob(filepath.Join(outDir, "frame-*.jpg"))
	if err != nil {
		return nil, "", err
	}
	for _, name := range stale {
		if err := os.Remove(name); err != nil {
			return nil, "", err
		}
	}
	pattern := filepath.Join(outDir, "frame-%03d.jpg")
	cmd := exec.CommandContext(ctx, "ffmpeg", "-y", "-i", path,
		"-vf", "fps="+fps+",scale=768:768:force_original_aspect_ratio=decrease",
		"-frames:v", strconv.Itoa(cap),
		"-q:v", "2",
		pattern,
	)
	if output, err := cmd.CombinedOutput(); err != nil {
		return nil, "", fmt.Errorf("ffmpeg: %w: %s", err, output)
	}
	matches, err := filepath.Glob(filepath.Join(outDir, "frame-*.jpg"))
	if err != nil {
		return nil, "", err
	}
	if len(matches) == 0 {
		return nil, "", fmt.Errorf("%s produced no frames", path)
	}
	sort.Strings(matches)
	pages := make([]Page, 0, len(matches))
	for i, image := range matches {
		number := i + 1
		pages = append(pages, Page{
			Number:      number,
			ImagePath:   image,
			TimestampMS: (number - 1) * intervalMS,
			IntervalMS:  intervalMS,
			HasTime:     true,
		})
	}
	audioPath := ""
	if hasAudio, err := probeAudio(ctx, path); err != nil {
		return nil, "", err
	} else if hasAudio {
		audioPath = filepath.Join(outDir, "audio.wav")
		audio := exec.CommandContext(ctx, "ffmpeg", "-y", "-i", path,
			"-vn", "-ac", "1", "-ar", "16000", audioPath)
		if output, err := audio.CombinedOutput(); err != nil {
			return nil, "", fmt.Errorf("ffmpeg audio: %w: %s", err, output)
		}
	}
	return pages, audioPath, nil
}

func probeDuration(ctx context.Context, path string) (float64, error) {
	cmd := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "csv=p=0", path)
	output, err := cmd.Output()
	if err != nil {
		return 0, fmt.Errorf("ffprobe: %w", err)
	}
	return strconv.ParseFloat(strings.TrimSpace(string(output)), 64)
}

func probeAudio(ctx context.Context, path string) (bool, error) {
	cmd := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-select_streams", "a", "-show_entries", "stream=codec_type", "-of", "csv=p=0", path)
	output, err := cmd.Output()
	if err != nil {
		return false, fmt.Errorf("ffprobe audio: %w", err)
	}
	return strings.TrimSpace(string(output)) != "", nil
}
