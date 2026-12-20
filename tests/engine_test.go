//go:build fakes

package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/dlebee/credential-vault/core/audit"
	"github.com/dlebee/credential-vault/core/egress"
	"github.com/dlebee/credential-vault/core/engine"
	biofake "github.com/dlebee/credential-vault/core/fakes/biometric"
	inetfake "github.com/dlebee/credential-vault/core/fakes/internet"
	promptfake "github.com/dlebee/credential-vault/core/fakes/prompt"
	sealfake "github.com/dlebee/credential-vault/core/fakes/sealer"
	vmfake "github.com/dlebee/credential-vault/core/fakes/vm"
	"github.com/dlebee/credential-vault/core/installer"
	"github.com/dlebee/credential-vault/core/ports/biometric"
	"github.com/dlebee/credential-vault/core/ports/releases"
	"github.com/dlebee/credential-vault/core/ports/sealer"
	"github.com/dlebee/credential-vault/core/vaults"
	"github.com/dlebee/credential-vault/guest/agent"
	"github.com/dlebee/credential-vault/guest/supervisor"
	"github.com/dlebee/credential-vault/spec/protocol"
)

func TestEngineStarterFlow(t *testing.T) {
	for _, p := range plugins() {
		if !p.Starter {
			continue
		}
		p := p
		t.Run(p.ID, func(t *testing.T) {
			h := newEngineHarness(t, p)
			h.approve(1) // creating a vault asks Touch ID
			if _, err := h.eng.CreateVault(context.Background(), "prod", vaults.Options{UnlockFor: 15 * time.Minute}); err != nil {
				t.Fatal(err)
			}
			h.approve(1)
			if err := h.eng.Unlock(context.Background(), "prod", "unlock prod", 0); err != nil {
				t.Fatal(err)
			}

			src := installer.Source{
				Repo:   releases.Repo{Owner: p.Owner, Name: p.Repo},
				Folder: &releases.LocalFolder{Dir: h.dist},
			}
			plan, err := h.eng.Plan(context.Background(), src, "prod", nil)
			if err != nil {
				t.Fatalf("plan: %v", err)
			}
			h.approve(1)
			if err := h.eng.Install(context.Background(), plan, installer.Choices{}, "Add Starter to vault prod."); err != nil {
				t.Fatalf("install: %v", err)
			}

			view, err := h.eng.PluginView(context.Background(), "prod", p.ID)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(view), "plugin view failed") {
				t.Fatalf("view %s", view)
			}
			assertNoSecret(t, h, view)

			view, err = h.eng.PluginEvent(context.Background(), "prod", p.ID, protocol.UIParams{Kind: protocol.UIClick, ID: "check"})
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(view), "checking") {
				t.Fatalf("busy view %s", view)
			}
			assertNoSecret(t, h, view)
			waitUntil(t, func() bool {
				v, err := h.eng.PluginView(context.Background(), "prod", p.ID)
				if err != nil {
					return false
				}
				view = v
				return strings.Contains(string(v), "noted is up")
			})
			assertNoSecret(t, h, view)

			if err := h.prompt.Script(promptfake.Answer{Value: []byte(secretToken)}); err != nil {
				t.Fatal(err)
			}
			view, err = h.eng.PluginEvent(context.Background(), "prod", p.ID, protocol.UIParams{Kind: protocol.UIClick, ID: "ask-secret"})
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(view), "delivered") {
				t.Fatalf("secret view %s", view)
			}
			assertNoSecret(t, h, view)
			got, err := os.ReadFile(h.secretOut)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != secretToken {
				t.Fatalf("daemon received %q", got)
			}

			view, err = h.eng.PluginEvent(context.Background(), "prod", p.ID, protocol.UIParams{Kind: protocol.UIClick, ID: "export"})
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(view), "exported") {
				t.Fatalf("export view %s", view)
			}
			assertNoSecret(t, h, view)
			per := filepath.Join(h.root, "exports", p.ID, "notes", "prod.txt")
			if _, err := os.Stat(per); err != nil {
				t.Fatalf("per-vault export: %v", err)
			}
			shared := filepath.Join(h.root, "exports", p.ID, "notes", "all.txt")
			if _, err := os.Stat(shared); err != nil {
				t.Fatalf("shared export: %v", err)
			}

			if err := h.eng.Lock("prod"); err != nil {
				t.Fatal(err)
			}
			assertNoSecret(t, h, view)
		})
	}
}

type engineHarness struct {
	t         *testing.T
	root      string
	eng       *engine.Engine
	bio       *biofake.Approver
	prompt    *promptfake.Prompter
	hyper     *vmfake.Hypervisor
	inet      *inetfake.Internet
	dist      string
	daemon    string
	secretOut string
	plugin    plugin
}

type bridge struct{ a biometric.Approver }

func (b bridge) Approve(ctx context.Context, req sealer.Request) (sealer.Result, error) {
	res, err := b.a.Approve(ctx, biometric.Request{Vault: req.Vault, Reason: req.Reason})
	if err != nil {
		return sealer.Result{}, err
	}
	switch res {
	case biometric.Approved:
		return sealer.Result{Decision: sealer.Approved}, nil
	case biometric.TimedOut:
		return sealer.Result{Decision: sealer.TimedOut}, nil
	default:
		return sealer.Result{Decision: sealer.Cancelled}, nil
	}
}

type pubDNS struct{}

func (pubDNS) LookupIPAddr(context.Context, string) ([]net.IPAddr, error) {
	return []net.IPAddr{{IP: net.ParseIP("1.2.3.4")}}, nil
}

type nopUnlock struct{}

func (nopUnlock) Unlock(context.Context, []byte) error { return nil }

func newEngineHarness(t *testing.T, p plugin, more ...plugin) *engineHarness {
	t.Helper()
	// Daemons of extra plugins in the same vault (an integration recipe
	// installs two), built for this Mac like the main one.
	extra := map[string]string{}
	for _, m := range more {
		bin := filepath.Join(t.TempDir(), m.Daemon)
		b := exec.Command("go", "build", "-trimpath", "-tags", "fakes", "-o", bin, "./"+m.Daemon)
		b.Dir = filepath.Join(repoRoot(t), m.Dir)
		if out, err := b.CombinedOutput(); err != nil {
			t.Fatalf("build %s daemon: %v\n%s", m.ID, err, out)
		}
		extra[m.ID+"/"+m.Daemon] = bin
	}
	rootDir := filepath.Join(repoRoot(t), p.Dir)
	dist := filepath.Join(rootDir, "dist")
	if _, err := os.Stat(filepath.Join(dist, "cvplugin.yaml")); err != nil {
		t.Fatalf("dist (run make dist): %v", err)
	}

	daemon := filepath.Join(t.TempDir(), p.Daemon)
	build := exec.Command("go", "build", "-trimpath", "-tags", "fakes", "-o", daemon, "./"+p.Daemon)
	build.Dir = rootDir
	if b, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build daemon: %v\n%s", err, b)
	}

	root, err := os.MkdirTemp("/tmp", "cvsdk")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })

	bio := biofake.New()
	pr := promptfake.New()
	enc := sealfake.New(bridge{a: bio})
	hyper := vmfake.New()
	inet, err := inetfake.Start(inetfake.Config{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = inet.Close() })
	caFile := filepath.Join(root, "fake-ca.pem")
	if err := os.WriteFile(caFile, inet.CACertPEM(), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SSL_CERT_FILE", caFile)
	secretOut := filepath.Join(root, "secret-out")
	t.Setenv("CV_HELLO_TEST_SECRET_OUT", secretOut)

	h := &engineHarness{t: t, root: root, bio: bio, prompt: pr, hyper: hyper, inet: inet, dist: dist, daemon: daemon, secretOut: secretOut, plugin: p}
	if err := hyper.SetGuest(h.guest); err != nil {
		t.Fatal(err)
	}
	eng, err := engine.New(engine.Config{
		Root:        root,
		Approver:    bio,
		Sealer:      enc,
		Hypervisor:  hyper,
		Prompt:      pr,
		DialContext: h.dial,
		Resolver:    pubDNS{},
		Arch:        runtime.GOARCH,
		DaemonFile: func(pluginID, daemonName, installed string) (string, error) {
			if pluginID == p.ID && daemonName == p.Daemon {
				return daemon, nil
			}
			if bin, ok := extra[pluginID+"/"+daemonName]; ok {
				return bin, nil
			}
			return installed, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = eng.Close() })
	h.eng = eng
	// First run: the recovery code is made (Touch ID) before any vault.
	h.approve(1)
	if err := eng.Setup(context.Background()); err != nil {
		t.Fatalf("setup: %v", err)
	}
	return h
}

func (h *engineHarness) dial(ctx context.Context, network, address string) (net.Conn, error) {
	host, ok := egress.DialHost(ctx)
	if !ok {
		return nil, fmt.Errorf("missing dial host for %s", address)
	}
	return h.inet.DialContext(ctx, network, net.JoinHostPort(host, "443"))
}

func (h *engineHarness) guest(g vmfake.GuestEnv) {
	dir, err := os.MkdirTemp("", "cvg")
	if err != nil {
		return
	}
	defer os.RemoveAll(dir)
	sup, err := supervisor.New(supervisor.Config{
		Vault:      g.Vault(),
		Dir:        filepath.Join(dir, "run"),
		DataDir:    filepath.Join(dir, "data"),
		KillWait:   200 * time.Millisecond,
		ListenWait: 3 * time.Second,
	})
	if err != nil {
		return
	}
	ag, err := agent.New(agent.Config{
		Vault:      g.Vault(),
		ToolsDir:   filepath.Join(dir, "tools"),
		DaemonsDir: filepath.Join(dir, "daemons"),
		Supervisor: sup,
		Unlocker:   nopUnlock{},
		DialHost:   func() (net.Conn, error) { return g.DialHost(3128) },
	})
	if err != nil {
		return
	}
	ln, err := g.ListenVsock(agent.DefaultVsockPort)
	if err != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = ag.Serve(ctx, ln) }()
	<-g.Stopping()
	cancel()
	_ = ln.Close()
	shut, done := context.WithTimeout(context.Background(), 2*time.Second)
	_ = sup.Shutdown(shut)
	done()
}

func (h *engineHarness) approve(n int) {
	h.t.Helper()
	seq := make([]biometric.Result, n)
	for i := range seq {
		seq[i] = biometric.Approved
	}
	if err := h.bio.Script(seq...); err != nil {
		h.t.Fatal(err)
	}
}

func waitUntil(t *testing.T, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timed out waiting for the plugin view")
}

func assertNoSecret(t *testing.T, h *engineHarness, view json.RawMessage) {
	t.Helper()
	if strings.Contains(string(view), secretToken) {
		t.Fatal("token in view")
	}
	for _, line := range h.eng.Logs() {
		if strings.Contains(line.Message, secretToken) {
			t.Fatal("token in log")
		}
	}
	entries, err := h.eng.Audit("prod", audit.Filter{})
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		raw, _ := json.Marshal(e)
		if strings.Contains(string(raw), secretToken) {
			t.Fatalf("token in audit %s", raw)
		}
	}
}
