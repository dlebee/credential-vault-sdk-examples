package tests

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(1)
	if !ok {
		t.Fatal("runtime.Caller")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), ".."))
}

func rewriteRoot(t *testing.T) string {
	t.Helper()
	if v := os.Getenv("REWRITE"); v != "" {
		if filepath.IsAbs(v) {
			return v
		}
		return filepath.Join(repoRoot(t), v)
	}
	return filepath.Join(repoRoot(t), "..", "credential-vault-rewrite")
}
