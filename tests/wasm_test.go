package tests

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dlebee/credential-vault/core/wasmhost"
	"github.com/dlebee/credential-vault/spec/components"
	"github.com/dlebee/credential-vault/spec/protocol"
)

func TestPluginWasm(t *testing.T) {
	root := repoRoot(t)
	for _, p := range plugins() {
		p := p
		t.Run(p.ID, func(t *testing.T) {
			wasm, err := os.ReadFile(filepath.Join(root, p.Dir, "dist", "plugin.wasm"))
			if err != nil {
				t.Fatalf("plugin.wasm (run make dist): %v", err)
			}
			host := newFakeHost()
			plug, err := wasmhost.Load(context.Background(), wasm, wasmhost.Limits{Host: host.Handle})
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			t.Cleanup(func() { _ = plug.Close() })

			start, err := json.Marshal(protocol.StartParams{
				Vault:    "prod",
				Channels: toProtocolChannels(p.Channels),
			})
			if err != nil {
				t.Fatal(err)
			}
			got, err := plug.Call(context.Background(), protocol.MethodStart, start)
			if err != nil {
				t.Fatalf("start: %v", err)
			}
			if len(got) > 0 && string(got) != "{}" {
				t.Fatalf("start result %s", got)
			}

			for i, ev := range p.Events {
				view, err := plug.Call(context.Background(), protocol.MethodUI, ev)
				if err != nil {
					t.Fatalf("ui %s: %v", ev, err)
				}
				if err := components.Validate(view); err != nil {
					t.Fatalf("ui tree %d: %v\n%s", i, err, view)
				}
				if strings.Contains(string(view), secretToken) {
					t.Fatal("secret appeared in a view")
				}
			}

			merge, err := json.Marshal(protocol.MergeParams{Files: map[string]string{
				"prod": base64.StdEncoding.EncodeToString([]byte("lab from prod\n")),
			}})
			if err != nil {
				t.Fatal(err)
			}
			merged, err := plug.Call(context.Background(), protocol.MethodMerge, merge)
			if err != nil {
				t.Fatalf("merge: %v", err)
			}
			var result protocol.MergeResult
			if err := json.Unmarshal(merged, &result); err != nil {
				t.Fatalf("merge result: %v %s", err, merged)
			}
			if p.Starter {
				body, err := base64.StdEncoding.DecodeString(result.ContentBase64)
				if err != nil {
					t.Fatalf("merge content: %v", err)
				}
				if string(body) != "lab from prod\n" {
					t.Fatalf("merged export %q, want the per-vault input", body)
				}
			}

			stop, err := plug.Call(context.Background(), protocol.MethodStop, json.RawMessage(`{}`))
			if err != nil {
				t.Fatalf("stop: %v", err)
			}
			if len(stop) > 0 && string(stop) != "{}" {
				t.Fatalf("stop result %s", stop)
			}

			host.mu.Lock()
			defer host.mu.Unlock()
			for _, line := range host.logs {
				if strings.Contains(line, secretToken) {
					t.Fatal("secret appeared in a log")
				}
			}
			for _, event := range host.audits {
				if strings.Contains(event, secretToken) {
					t.Fatal("secret appeared in an audit event")
				}
			}
		})
	}
}

func toProtocolChannels(in map[string]channel) map[string]protocol.Channel {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]protocol.Channel, len(in))
	for name, ch := range in {
		out[name] = protocol.Channel{Address: ch.Address, CA: ch.CA, Cert: ch.Cert, Key: ch.Key}
	}
	return out
}

const secretToken = "s3cret-token"
