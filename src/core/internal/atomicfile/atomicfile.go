// Package atomicfile 提供跨平台并发安全的原子写盘工具。
//
// 使用同目录唯一临时文件（os.CreateTemp）+ Sync + Close + os.Rename，
// 避免多 goroutine 并发写同一目标文件时共享固定 ".tmp" 路径互相覆盖。
package atomicfile

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

// WriteFile 将 data 原子写入 path。目录不存在时自动创建。
func WriteFile(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create parent dir %s: %w", dir, err)
		}
	}

	base := filepath.Base(path)
	f, err := os.CreateTemp(dir, "."+base+".tmp-*")
	if err != nil {
		return fmt.Errorf("create temp file for %s: %w", path, err)
	}
	tmpName := f.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return fmt.Errorf("write temp file %s: %w", tmpName, err)
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return fmt.Errorf("sync temp file %s: %w", tmpName, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close temp file %s: %w", tmpName, err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(tmpName, perm); err != nil {
			return fmt.Errorf("chmod temp file %s: %w", tmpName, err)
		}
	}

	if err := renameWithRetry(tmpName, path); err != nil {
		return fmt.Errorf("rename %s -> %s: %w", tmpName, path, err)
	}
	cleanup = false
	return nil
}

// WriteFileWithBackup 先将旧内容备份到 path+".bak"（尽力而为），再原子写入新内容。
// 旧文件不存在或为空时跳过备份；备份失败不阻断正常落盘。
func WriteFileWithBackup(path string, data []byte, perm os.FileMode) error {
	if prev, err := os.ReadFile(path); err == nil && len(prev) > 0 {
		_ = WriteFile(path+".bak", prev, perm)
	}
	return WriteFile(path, data, perm)
}

func renameWithRetry(src, dst string) error {
	const maxAttempts = 5
	var lastErr error
	for i := 0; i < maxAttempts; i++ {
		if err := os.Rename(src, dst); err == nil {
			return nil
		} else {
			lastErr = err
		}
		if runtime.GOOS != "windows" {
			break
		}
		time.Sleep(time.Duration(10*(i+1)) * time.Millisecond)
	}
	return lastErr
}
