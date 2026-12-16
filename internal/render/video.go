package render

import (
	"fmt"
	"os"
	"path/filepath"
)

// Frames splits a motion-JPEG stream or an MJPEG AVI into one JPEG per frame.
// UBI 9 has no ffmpeg package, so this is the video path the injector can run.
func Frames(path, outDir string) ([]Page, error) {
	body, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	jpegs := splitJPEG(body)
	if len(jpegs) == 0 {
		return nil, fmt.Errorf("%s contains no JPEG frames", path)
	}
	if err := os.MkdirAll(outDir, 0o775); err != nil {
		return nil, err
	}
	pages := make([]Page, 0, len(jpegs))
	for i, jpeg := range jpegs {
		number := i + 1
		imagePath := filepath.Join(outDir, fmt.Sprintf("frame-%03d.jpg", number))
		if err := os.WriteFile(imagePath, jpeg, 0o644); err != nil {
			return nil, err
		}
		pages = append(pages, Page{
			Number:    number,
			ImagePath: imagePath,
			Text:      fmt.Sprintf("video frame %d", number),
		})
	}
	return pages, nil
}

func splitJPEG(body []byte) [][]byte {
	var frames [][]byte
	for i := 0; i+1 < len(body); i++ {
		if body[i] != 0xFF || body[i+1] != 0xD8 {
			continue
		}
		for end := i + 2; end+1 < len(body); end++ {
			if body[end] == 0xFF && body[end+1] == 0xD9 {
				frames = append(frames, append([]byte(nil), body[i:end+2]...))
				i = end + 1
				break
			}
		}
	}
	return frames
}
