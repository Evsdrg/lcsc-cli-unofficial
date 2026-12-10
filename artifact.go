package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// writeArtifact publishes a complete file after the write and close both succeed.
func writeArtifact(path string, content io.Reader) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".lcsc-*")
	if err != nil {
		return fmt.Errorf("写入 %s: %w", path, err)
	}
	defer os.Remove(f.Name())
	_, copyErr := io.Copy(f, content)
	closeErr := f.Close()
	if copyErr != nil {
		return fmt.Errorf("写入 %s: %w", path, copyErr)
	}
	if closeErr != nil {
		return fmt.Errorf("关闭 %s: %w", path, closeErr)
	}
	if err := os.Rename(f.Name(), path); err != nil {
		return fmt.Errorf("保存 %s: %w", path, err)
	}
	return nil
}
