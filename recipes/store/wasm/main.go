//go:build wasip1

// Recipe: store remembers small strings for this plugin in this vault.
// op is get, set or delete. store is for settings, not for secrets.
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
	label, err := storeGet("label")
	if err != nil || label == "" {
		label = "no label yet"
	}
	pdk.SetVar("label", []byte(label))
	_ = pdk.OutputJSON(map[string]any{})
	return 0
}

//go:wasmexport stop
func stop() int32 {
	pdk.SetVar("label", nil)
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
	if ev.Kind == "click" && ev.ID == "save" {
		if err := storeSet("label", "saved"); err != nil {
			pdk.SetVar("label", []byte(err.Error()))
		} else {
			pdk.SetVar("label", []byte("saved"))
		}
	}
	label := string(pdk.GetVar("label"))
	_ = pdk.OutputJSON(map[string]any{
		"stack": []any{
			map[string]any{"status": map[string]any{"level": "ready", "text": label}},
			map[string]any{"button": map[string]any{"id": "save", "label": "Save label"}},
		},
	})
	return 0
}

//go:wasmexport merge
func merge() int32 {
	_ = pdk.OutputJSON(map[string]string{"contentBase64": ""})
	return 0
}

func storeGet(key string) (string, error) {
	result, err := hostRequest("store", map[string]string{"op": "get", "key": key})
	if err != nil {
		return "", err
	}
	var out struct {
		Value string `json:"value"`
	}
	_ = json.Unmarshal(result, &out)
	return out.Value, nil
}

func storeSet(key, value string) error {
	_, err := hostRequest("store", map[string]string{"op": "set", "key": key, "value": value})
	return err
}

func hostRequest(method string, params any) (json.RawMessage, error) {
	req, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  method,
		"params":  params,
	})
	if err != nil {
		return nil, err
	}
	mem := pdk.AllocateBytes(req)
	out := cvHost(mem.Offset())
	if out == 0 {
		return nil, fmt.Errorf("empty host reply")
	}
	var resp struct {
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	found := pdk.FindMemory(out)
	if err := json.Unmarshal(found.ReadBytes(), &resp); err != nil {
		return nil, err
	}
	if resp.Error != nil {
		return nil, fmt.Errorf("%s", resp.Error.Message)
	}
	return resp.Result, nil
}
