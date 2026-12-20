//go:build wasip1

// Recipe: a table with select many, and a button whose needs names that
// table. The button stays disabled until at least one row is selected.
// A selection change arrives as ui kind select.
package main

import (
	"strings"

	pdk "github.com/extism/go-pdk"
)

func main() {}

//go:wasmexport start
func start() int32 {
	pdk.SetVar("picked", []byte("none"))
	_ = pdk.OutputJSON(map[string]any{})
	return 0
}

//go:wasmexport stop
func stop() int32 {
	pdk.SetVar("picked", nil)
	_ = pdk.OutputJSON(map[string]any{})
	return 0
}

//go:wasmexport ui
func ui() int32 {
	var ev struct {
		Kind string   `json:"kind"`
		ID   string   `json:"id"`
		Rows []string `json:"rows"`
	}
	if err := pdk.InputJSON(&ev); err != nil {
		pdk.SetError(err)
		return 1
	}
	if ev.Kind == "select" && ev.ID == "items" {
		if len(ev.Rows) == 0 {
			pdk.SetVar("picked", []byte("none"))
		} else {
			pdk.SetVar("picked", []byte(strings.Join(ev.Rows, ",")))
		}
	}
	if ev.Kind == "click" && ev.ID == "use" {
		pdk.SetVar("picked", []byte("used "+string(pdk.GetVar("picked"))))
	}
	_ = pdk.OutputJSON(view())
	return 0
}

//go:wasmexport merge
func merge() int32 {
	_ = pdk.OutputJSON(map[string]string{"contentBase64": ""})
	return 0
}

func view() map[string]any {
	picked := string(pdk.GetVar("picked"))
	if picked == "" {
		picked = "none"
	}
	return map[string]any{
		"stack": []any{
			map[string]any{"status": map[string]any{"level": "ready", "text": "picked " + picked}},
			map[string]any{"table": map[string]any{
				"id": "items",
				"columns": []any{
					map[string]any{"id": "name", "label": "Name"},
					map[string]any{"id": "kind", "label": "Kind"},
				},
				"rows": []any{
					map[string]any{"id": "alpha", "cells": map[string]string{"name": "alpha", "kind": "one"}},
					map[string]any{"id": "beta", "cells": map[string]string{"name": "beta", "kind": "two"}},
				},
				"select":     "many",
				"sortable":   false,
				"searchable": false,
			}},
			map[string]any{"button": map[string]any{"id": "use", "label": "Use selected", "needs": "items"}},
		},
	}
}
