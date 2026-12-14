package log

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// chunk is one 100KB write; MaxSize is in MB, so 11 chunks cross a 1MB limit.
var chunk = bytes.Repeat([]byte("x"), 100*1024)

func rotatingFile(t *testing.T, name string, perm os.FileMode) (string, *os.File) {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, perm)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return path, f
}

func writeChunks(t *testing.T, w interface{ Write([]byte) (int, error) }, n int) {
	t.Helper()
	for range n {
		if _, err := w.Write(chunk); err != nil {
			t.Fatalf("write: %v", err)
		}
	}
}

func TestRotationKeepsUnrelatedFiles(t *testing.T) {
	path, f := rotatingFile(t, "server", 0o644)
	unrelated := []string{"server.go", "server.yaml", "server.2026-notes"}
	for _, name := range unrelated {
		if err := os.WriteFile(filepath.Join(filepath.Dir(path), name), []byte("keep"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	w := newRotatingWriter(f, &RotationConfig{MaxSize: 1, MaxBackups: 1})
	writeChunks(t, w, 25)

	for _, name := range unrelated {
		if _, err := os.Stat(filepath.Join(filepath.Dir(path), name)); err != nil {
			t.Errorf("rotation removed unrelated file %s: %v", name, err)
		}
	}
}
