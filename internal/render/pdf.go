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

type Page struct {
	Number      int
	ImagePath   string
	Text        string
	TimestampMS int
	IntervalMS  int
	HasTime     bool
}

func Pages(ctx context.Context, pdfPath, outDir string) ([]Page, error) {
	if err := os.MkdirAll(outDir, 0o775); err != nil {
		return nil, err
	}
	prefix := filepath.Join(outDir, "page")
	cmd := exec.CommandContext(ctx, "pdftoppm", "-png", pdfPath, prefix)
	if output, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("pdftoppm: %w: %s", err, output)
	}
	matches, err := filepath.Glob(prefix + "-*.png")
	if err != nil {
		return nil, err
	}
	sort.Strings(matches)
	pages := make([]Page, 0, len(matches))
	for _, image := range matches {
		number, err := pageNumber(image)
		if err != nil {
			return nil, err
		}
		textCmd := exec.CommandContext(ctx, "pdftotext", "-f", strconv.Itoa(number), "-l", strconv.Itoa(number), "-layout", pdfPath, "-")
		text, err := textCmd.Output()
		if err != nil {
			return nil, fmt.Errorf("pdftotext page %d: %w", number, err)
		}
		pages = append(pages, Page{Number: number, ImagePath: image, Text: strings.TrimSpace(string(text))})
	}
	if len(pages) == 0 {
		return nil, fmt.Errorf("pdftoppm produced no pages for %s", pdfPath)
	}
	return pages, nil
}

func pageNumber(image string) (int, error) {
	base := strings.TrimSuffix(filepath.Base(image), ".png")
	part := base[strings.LastIndex(base, "-")+1:]
	number, err := strconv.Atoi(part)
	if err != nil {
		return 0, fmt.Errorf("page number in %s: %w", image, err)
	}
	return number, nil
}
