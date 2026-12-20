//go:build wasip1

// Recipe: provide an integration. Feed's daemon answers Board's
// v1/items. The Peek button shows the rule that keeps answers in the
// vault: plugin.wasm asking its own daemon for the integration method is
// refused, because those methods come only through the vault's relay.
package main

import (
	"encoding/json"

	pdk "github.com/extism/go-pdk"
)

func main() {}

//go:wasmexport start
func start() int32 { _ = pdk.OutputJSON(map[string]any{}); return 0 }

//go:wasmexport stop
func stop() int32 {
	pdk.SetVar("peek", nil)
	_ = pdk.OutputJSON(map[string]any{})
	return 0
}

//go:wasmexport ui
func ui() int32 {
	var ev struct {
		Kind string `json:"kind"`
		ID   string `json:"id"`
	}
	_ = pdk.InputJSON(&ev)
	if ev.Kind == "click" && ev.ID == "peek" {
		if raw, err := daemonCall("example/recipe-board/v1/items"); err != nil {
			pdk.SetVar("peek", []byte("refused: "+err.Error()))
		} else {
			pdk.SetVar("peek", append([]byte("answered: "), raw...))
		}
	}
	peek := string(pdk.GetVar("peek"))
	if peek == "" {
		peek = "not tried"
	}
	_ = pdk.OutputJSON(map[string]any{"stack": []any{
		map[string]any{"status": map[string]any{"level": "ready", "text": "Feed provides items to Board"}},
		map[string]any{"text": map[string]any{"value": "Open Board in this vault to see them.", "tone": "muted"}},
		map[string]any{"button": map[string]any{"id": "peek", "label": "Peek at the answer from here"}},
		map[string]any{"text": map[string]any{"value": "Peek: " + peek, "tone": "muted"}},
	}})
	return 0
}

//go:wasmexport merge
func merge() int32 {
	_ = pdk.OutputJSON(map[string]string{"contentBase64": ""})
	return 0
}

var _ = json.Marshal
