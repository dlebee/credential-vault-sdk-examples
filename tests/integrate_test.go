//go:build fakes

package tests

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dlebee/credential-vault/core/audit"
	"github.com/dlebee/credential-vault/core/installer"
	"github.com/dlebee/credential-vault/core/ports/releases"
	"github.com/dlebee/credential-vault/core/vaults"
	"github.com/dlebee/credential-vault/spec/protocol"
)

// The integration recipe through the real engine, agent and supervisor:
// Board shows what Feed provides, the call is audited, Feed's own
// plugin.wasm cannot ask for the answer, and without Feed Board says so.
func TestIntegrationRecipe(t *testing.T) {
	var board, feed plugin
	for _, p := range plugins() {
		switch p.ID {
		case "recipe-board":
			board = p
		case "recipe-feed":
			feed = p
		}
	}
	h := newEngineHarness(t, board, feed)
	ctx := context.Background()
	h.approve(1) // creating a vault asks Touch ID
	if _, err := h.eng.CreateVault(ctx, "prod", vaults.Options{UnlockFor: 15 * time.Minute}); err != nil {
		t.Fatal(err)
	}
	h.approve(1)
	if err := h.eng.Unlock(ctx, "prod", "unlock prod", 0); err != nil {
		t.Fatal(err)
	}
	install := func(p plugin) {
		t.Helper()
		src := installer.Source{
			Repo:   releases.Repo{Owner: p.Owner, Name: p.Repo},
			Folder: &releases.LocalFolder{Dir: filepath.Join(repoRoot(t), p.Dir, "dist")},
		}
		plan, err := h.eng.Plan(ctx, src, "prod", nil)
		if err != nil {
			t.Fatalf("plan %s: %v", p.ID, err)
		}
		h.approve(1)
		if err := h.eng.Install(ctx, plan, installer.Choices{}, "Add "+p.ID+" to vault prod."); err != nil {
			t.Fatalf("install %s: %v", p.ID, err)
		}
	}

	// Board alone: no provider yet.
	install(board)
	view, err := h.eng.PluginView(ctx, "prod", board.ID)
	if err != nil || !strings.Contains(string(view), "No plugin in this vault provides items") {
		t.Fatalf("board alone: %v %s", err, view)
	}

	// With Feed: Board lists Feed's items.
	install(feed)
	defer func() { t.Logf("last board view: %s", view) }()
	waitUntil(t, func() bool {
		v, err := h.eng.PluginView(ctx, "prod", board.ID)
		view = v
		return err == nil && strings.Contains(string(v), "hello from Feed in prod")
	})
	if !strings.Contains(string(view), `"from":"Feed"`) {
		t.Fatalf("board view: %s", view)
	}

	// The relayed call is in the audit log.
	waitUntil(t, func() bool {
		entries, err := h.eng.Audit("prod", audit.Filter{})
		if err != nil {
			return false
		}
		for _, e := range entries {
			if e.Kind == "integration.call" && e.Plugin == board.ID && e.Fields["to"] == feed.ID && e.Fields["call"] == "example/recipe-board/v1/items" {
				return true
			}
		}
		return false
	})

	// Feed's plugin.wasm asking its own daemon for the integration method
	// is refused: answers travel only between daemons in the vault.
	view, err = h.eng.PluginEvent(ctx, "prod", feed.ID, protocol.UIParams{Kind: protocol.UIClick, ID: "peek"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(view), "refused: integration calls come only from plugins in this vault") || strings.Contains(string(view), "hello from Feed") {
		t.Fatalf("peek: %s", view)
	}
}
