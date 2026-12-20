//go:build wasip1

package main

import (
	"encoding/json"
	"errors"
	"sync/atomic"

	pdk "github.com/extism/go-pdk"
)

var nextID atomic.Int64

//go:wasmimport extism:host/user cv
func cvHost(offset uint64) uint64

// daemonCall asks this plugin's own daemon through the app.
func daemonCall(method string) (json.RawMessage, error) {
	id := nextID.Add(1)
	req := map[string]any{
		"jsonrpc": "2.0", "id": id, "method": "daemon",
		"params": map[string]any{
			"daemon": "reciped",
			"call":   map[string]any{"jsonrpc": "2.0", "id": id, "method": method},
		},
	}
	b, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	mem := pdk.AllocateBytes(b)
	out := cvHost(mem.Offset())
	if out == 0 {
		return nil, errors.New("no answer from the app")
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
		return nil, errors.New(resp.Error.Message)
	}
	return resp.Result, nil
}
