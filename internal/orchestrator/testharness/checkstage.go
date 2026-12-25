package testharness

import (
	"os"
	"path/filepath"
	"testing"
)

// WriteCommitted puts a file into the repository's history, so a fixture can
// be a Go module with packages the change under test then touches.
func WriteCommitted(t *testing.T, repository, relative, content string) {
	t.Helper()
	path := filepath.Join(repository, filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	RunPipelineGit(t, repository, "add", relative)
	RunPipelineGit(t, repository, "commit", "-m", "add "+relative)
}
