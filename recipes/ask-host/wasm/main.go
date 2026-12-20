//go:build wasip1

// Recipe: a dynamic network rule. The plugin calls askHost; the app asks
// the user with Touch ID. networkRules.dynamic must be true.
package main

import (
	"encoding/json"
	"fmt"

	pdk "github.com/extism/go-pdk"
)

//go:wasmimport extism:host/user cv
func cvHost(offset uint64) uint64

func main() {}

//go:wasmexport start
func start() int32 {
	pdk.SetVar("status", []byte("press Allow to ask for example.com"))
	pdk.SetVar("level", []byte("warning"))
	_ = pdk.OutputJSON(map[string]any{})
	return 0
}

//go:wasmexport stop
func stop() int32 {
	pdk.SetVar("status", nil)
	pdk.SetVar("level", nil)
	_ = pdk.OutputJSON(map[string]any{})
	return 0
}

//go:wasmexport ui
func ui() int32 {
	var ev struct {
		Kind string `json:"kind"`
		ID   string `json:"id"`
	}
	if err := pdk.InputJSON(&ev); err != nil {
		pdk.SetError(err)
		return 1
	}
	if ev.Kind == "click" && ev.ID == "allow" {
		if err := askHost(); err != nil {
			pdk.SetVar("level", []byte("warning"))
			pdk.SetVar("status", []byte(err.Error()))
		} else {
			pdk.SetVar("level", []byte("ready"))
			pdk.SetVar("status", []byte("example.com:443 allowed"))
		}
	}
	_ = pdk.OutputJSON(view())
	return 0
}

//go:wasmexport merge
func merge() int32 {
	_ = pdk.OutputJSON(map[string]string{"contentBase64": ""})
	return 0
}

func askHost() error {
	req, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "askHost",
		"params": map[string]string{
			"host":   "example.com:443",
			"reason": "Allow the recipe to reach example.com",
		},
	})
	reply, err := callHost(req)
	if err != nil {
		return err
	}
	var resp struct {
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(reply, &resp); err != nil {
		return err
	}
	if resp.Error != nil {
		return fmt.Errorf("%s", resp.Error.Message)
	}
	return nil
}

func callHost(b []byte) ([]byte, error) {
	mem := pdk.AllocateBytes(b)
	out := cvHost(mem.Offset())
	if out == 0 {
		return nil, nil
	}
	found := pdk.FindMemory(out)
	return found.ReadBytes(), nil
}

func view() map[string]any {
	level := string(pdk.GetVar("level"))
	if level == "" {
		level = "warning"
	}
	status := string(pdk.GetVar("status"))
	if status == "" {
		status = "press Allow to ask for example.com"
	}
	return map[string]any{
		"stack": []any{
			map[string]any{"status": map[string]any{"level": level, "text": status}},
			map[string]any{"heading": map[string]any{"value": "Ask host"}},
			map[string]any{"text": map[string]any{"value": "dynamic rules ask once per host", "tone": "muted"}},
			map[string]any{"button": map[string]any{"id": "allow", "label": "Allow example.com"}},
		},
	}
}
