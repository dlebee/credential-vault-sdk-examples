//go:build wasip1

// Recipe: addTool installs one optional tool named in the manifest.
// The app asks Touch ID, resolves the tool, and pushes it into the vault.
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
	pdk.SetVar("status", []byte("helper is optional"))
	_ = pdk.OutputJSON(map[string]any{})
	return 0
}

//go:wasmexport stop
func stop() int32 {
	pdk.SetVar("status", nil)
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
	if ev.Kind == "click" && ev.ID == "add-tool" {
		if err := addTool(); err != nil {
			pdk.SetVar("status", []byte(err.Error()))
		} else {
			pdk.SetVar("status", []byte("helper added"))
		}
	}
	status := string(pdk.GetVar("status"))
	_ = pdk.OutputJSON(map[string]any{
		"stack": []any{
			map[string]any{"status": map[string]any{"level": "ready", "text": status}},
			map[string]any{"button": map[string]any{"id": "add-tool", "label": "Add helper"}},
		},
	})
	return 0
}

//go:wasmexport merge
func merge() int32 {
	_ = pdk.OutputJSON(map[string]string{"contentBase64": ""})
	return 0
}

func addTool() error {
	req, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "addTool",
		"params":  map[string]string{"tool": "helper"},
	})
	mem := pdk.AllocateBytes(req)
	out := cvHost(mem.Offset())
	if out == 0 {
		return fmt.Errorf("empty host reply")
	}
	var resp struct {
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	found := pdk.FindMemory(out)
	if err := json.Unmarshal(found.ReadBytes(), &resp); err != nil {
		return err
	}
	if resp.Error != nil {
		return fmt.Errorf("%s", resp.Error.Message)
	}
	return nil
}
