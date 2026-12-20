package tests

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestGoAndRustDistReproducible builds the Go and Rust starters twice
// and checks that dist/SHA256SUMS is unchanged. TypeScript is left out:
// extism-js v1.7.0 snapshots QuickJS with Wizer, and that snapshot is
// not byte-stable.
func TestGoAndRustDistReproducible(t *testing.T) {
	root := repoRoot(t)
	for _, dir := range []string{"go", "rust"} {
		dir := dir
		t.Run(dir, func(t *testing.T) {
			pluginDir := filepath.Join(root, dir)
			first := buildDistSums(t, pluginDir)
			second := buildDistSums(t, pluginDir)
			if first != second {
				t.Fatalf("%s dist digests changed between builds\nfirst:\n%s\nsecond:\n%s", dir, first, second)
			}
		})
	}
}

func buildDistSums(t *testing.T, pluginDir string) string {
	t.Helper()
	cmd := exec.Command("make", "dist")
	cmd.Dir = pluginDir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("make dist in %s: %v\n%s", pluginDir, err, out)
	}
	body, err := os.ReadFile(filepath.Join(pluginDir, "dist", "SHA256SUMS"))
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}
