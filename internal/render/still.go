package render

import (
	"io"
	"os"
	"path/filepath"
)

// Still copies one PNG or JPEG in as sample 1.
func Still(path, outDir string) ([]Page, error) {
	if err := os.MkdirAll(outDir, 0o775); err != nil {
		return nil, err
	}
	ext := filepath.Ext(path)
	dest := filepath.Join(outDir, "frame-001"+ext)
	in, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer in.Close()
	out, err := os.Create(dest)
	if err != nil {
		return nil, err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return nil, err
	}
	if err := out.Close(); err != nil {
		return nil, err
	}
	return []Page{{
		Number:    1,
		ImagePath: dest,
	}}, nil
}
