package tests

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestTemplateBuilds copies each starter with template/new-plugin.sh and
// builds dist/ in the new folder. The TypeScript plugin must build on
// its own: tools-fetch.sh and tools/ live inside that folder.
func TestTemplateBuilds(t *testing.T) {
	root := repoRoot(t)
	script := filepath.Join(root, "template", "new-plugin.sh")
	for _, from := range []string{"go", "rust", "typescript"} {
		from := from
		t.Run(from, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "plugin")
			cmd := exec.Command(script,
				"--from", from,
				"--id", "my-plugin",
				"--name", "My Plugin",
				"--repo", "github.com/example/my-plugin",
				"--out", out,
			)
			if b, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("new-plugin.sh: %v\n%s", err, b)
			}
			if from == "typescript" {
				if _, err := os.Stat(filepath.Join(out, "tools-fetch.sh")); err != nil {
					t.Fatalf("copied plugin is missing tools-fetch.sh: %v", err)
				}
			}
			build := exec.Command("make", "dist")
			build.Dir = out
			if b, err := build.CombinedOutput(); err != nil {
				t.Fatalf("make dist: %v\n%s", err, b)
			}
			for _, name := range []string{"cvplugin.yaml", "plugin.wasm", "SHA256SUMS"} {
				if _, err := os.Stat(filepath.Join(out, "dist", name)); err != nil {
					t.Fatalf("dist %s: %v", name, err)
				}
			}
		})
	}
}
