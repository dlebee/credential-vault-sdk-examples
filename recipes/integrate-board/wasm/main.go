//go:build wasip1

// Recipe: accept an integration. Board's tab asks its daemon for items;
// the daemon gathers them from every plugin in the vault that provides
// v1/items. plugin.wasm never talks to the providers itself.
package main

import (
	"encoding/json"

	pdk "github.com/extism/go-pdk"
)

func main() {}

//go:wasmexport start
func start() int32 { _ = pdk.OutputJSON(map[string]any{}); return 0 }

//go:wasmexport stop
func stop() int32 { _ = pdk.OutputJSON(map[string]any{}); return 0 }

//go:wasmexport ui
func ui() int32 {
	_ = pdk.OutputJSON(view())
	return 0
}

func view() map[string]any {
	raw, err := daemonCall("items")
	if err != nil {
		return map[string]any{"stack": []any{
			map[string]any{"status": map[string]any{"level": "warning", "text": "could not ask for items: " + err.Error()}},
		}}
	}
	var got struct {
		Providers int `json:"providers"`
		Items     []struct {
			From string `json:"from"`
			Text string `json:"text"`
		} `json:"items"`
	}
	_ = json.Unmarshal(raw, &got)
	if got.Providers == 0 {
		return map[string]any{"stack": []any{
			map[string]any{"status": map[string]any{"level": "warning", "text": "No plugin in this vault provides items"}},
			map[string]any{"text": map[string]any{"value": "Add Feed (or any plugin that provides example/recipe-board v1/items) to this vault.", "tone": "muted"}},
		}}
	}
	rows := make([]any, 0, len(got.Items))
	for i, it := range got.Items {
		rows = append(rows, map[string]any{
			"id":    "item-" + itoa(i),
			"cells": map[string]string{"from": it.From, "text": it.Text},
		})
	}
	return map[string]any{"stack": []any{
		map[string]any{"status": map[string]any{"level": "ready", "text": "items from " + itoa(got.Providers) + " plugin(s)"}},
		map[string]any{"table": map[string]any{
			"id":         "items",
			"columns":    []any{map[string]any{"id": "from", "label": "From"}, map[string]any{"id": "text", "label": "Item"}},
			"rows":       rows,
			"select":     "none",
			"sortable":   false,
			"searchable": false,
			"empty":      "no items",
		}},
	}}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	return s
}

//go:wasmexport merge
func merge() int32 {
	_ = pdk.OutputJSON(map[string]string{"contentBase64": ""})
	return 0
}
