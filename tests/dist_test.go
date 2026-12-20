package tests

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dlebee/credential-vault/spec/manifest"
)

func TestRewritePresent(t *testing.T) {
	root := rewriteRoot(t)
	if _, err := os.Stat(filepath.Join(root, "spec", "manifest")); err != nil {
		t.Fatalf("rewrite checkout %s: %v", root, err)
	}
}

func TestManifestsAndDist(t *testing.T) {
	root := repoRoot(t)
	for _, p := range plugins() {
		p := p
		t.Run(p.ID, func(t *testing.T) {
			dir := filepath.Join(root, p.Dir)
			src, err := os.ReadFile(filepath.Join(dir, "cvplugin.yaml"))
			if err != nil {
				t.Fatal(err)
			}
			m, err := manifest.Parse(src)
			if err != nil {
				t.Fatalf("source manifest: %v", err)
			}
			if m.ID != p.ID {
				t.Fatalf("id %s, want %s", m.ID, p.ID)
			}

			dist := filepath.Join(dir, "dist")
			raw, err := os.ReadFile(filepath.Join(dist, "cvplugin.yaml"))
			if err != nil {
				t.Fatalf("dist manifest (run make dist): %v", err)
			}
			built, err := manifest.Parse(raw)
			if err != nil {
				t.Fatalf("dist manifest: %v", err)
			}
			sums := readSHA256SUMS(t, filepath.Join(dist, "SHA256SUMS"))
			entries, err := os.ReadDir(dist)
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range entries {
				if e.Name() == "SHA256SUMS" {
					continue
				}
				sum := fileSHA256(t, filepath.Join(dist, e.Name()))
				if sums[e.Name()] != sum {
					t.Errorf("%s digest %s, SHA256SUMS %s", e.Name(), sum, sums[e.Name()])
				}
			}
			for name, digest := range built.Assets {
				want := "sha256:" + fileSHA256(t, filepath.Join(dist, name))
				if digest != want {
					t.Errorf("asset %s digest %s, want %s", name, digest, want)
				}
			}
			home, _ := os.UserHomeDir()
			usersPrefix := "/" + "Users" + "/"
			for _, e := range entries {
				body, err := os.ReadFile(filepath.Join(dist, e.Name()))
				if err != nil {
					t.Fatal(err)
				}
				if strings.Contains(string(body), usersPrefix) {
					t.Errorf("%s contains a home directory prefix", e.Name())
				}
				if home != "" && strings.Contains(string(body), home) {
					t.Errorf("%s contains the home directory path", e.Name())
				}
			}
		})
	}
}

func readSHA256SUMS(t *testing.T, path string) map[string]string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	out := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		sum, name, ok := strings.Cut(line, "  ")
		if !ok {
			fields := strings.Fields(line)
			if len(fields) != 2 {
				t.Fatalf("SHA256SUMS line %q", line)
			}
			sum, name = fields[0], fields[1]
		}
		out[name] = sum
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func fileSHA256(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
