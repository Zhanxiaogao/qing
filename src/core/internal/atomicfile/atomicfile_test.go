package atomicfile

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestWriteFileAndBackup(t *testing.T) {
	dir := t.TempDir()
	dst := filepath.Join(dir, "sub", "config.json")

	first := []byte(`{"v":1}`)
	if err := WriteFileWithBackup(dst, first, 0o644); err != nil {
		t.Fatalf("first write failed: %v", err)
	}
	got, err := os.ReadFile(dst)
	if err != nil || !bytes.Equal(got, first) {
		t.Fatalf("first read got=%q err=%v", got, err)
	}
	if _, err := os.Stat(dst + ".bak"); !os.IsNotExist(err) {
		t.Fatalf("expected no .bak on initial write, got err=%v", err)
	}

	second := []byte(`{"v":2}`)
	if err := WriteFileWithBackup(dst, second, 0o644); err != nil {
		t.Fatalf("second write failed: %v", err)
	}
	got, err = os.ReadFile(dst)
	if err != nil || !bytes.Equal(got, second) {
		t.Fatalf("second read got=%q err=%v", got, err)
	}
	bak, err := os.ReadFile(dst + ".bak")
	if err != nil || !bytes.Equal(bak, first) {
		t.Fatalf("backup read got=%q err=%v", bak, err)
	}
}

func TestWriteFileConcurrent(t *testing.T) {
	dir := t.TempDir()
	dst := filepath.Join(dir, "concurrent.json")

	const workers = 12
	var wg sync.WaitGroup
	errCh := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			payload := []byte(fmt.Sprintf(`{"worker":%d,"pad":"%064d"}`, id, id))
			if err := WriteFile(dst, payload, 0o644); err != nil {
				errCh <- err
			}
		}(i)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatalf("concurrent write error: %v", err)
	}

	data, err := os.ReadFile(dst)
	if err != nil || len(data) == 0 || data[0] != '{' || data[len(data)-1] != '}' {
		t.Fatalf("corrupted final file: %q err=%v", data, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("readdir failed: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "concurrent.json" {
		t.Fatalf("leftover temp files: %d", len(entries))
	}
}
