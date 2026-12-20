//go:build wasip1

// Recipe: tabs. The host switches tabs itself and does not send an event.
package main

import (
	pdk "github.com/extism/go-pdk"
)

func main() {}

//go:wasmexport start
func start() int32 {
	_ = pdk.OutputJSON(map[string]any{})
	return 0
}

//go:wasmexport stop
func stop() int32 {
	_ = pdk.OutputJSON(map[string]any{})
	return 0
}

//go:wasmexport ui
func ui() int32 {
	_ = pdk.OutputJSON(map[string]any{
		"stack": []any{
			map[string]any{"status": map[string]any{"level": "ready", "text": "two tabs"}},
			map[string]any{"tabs": map[string]any{
				"id":       "recipe-tabs",
				"selected": "home",
				"tabs": []any{
					map[string]any{
						"id":    "home",
						"label": "Home",
						"children": []any{
							map[string]any{"text": map[string]any{"value": "Home tab"}},
						},
					},
					map[string]any{
						"id":    "settings",
						"label": "Settings",
						"children": []any{
							map[string]any{"text": map[string]any{"value": "Settings tab"}},
						},
					},
				},
			}},
		},
	})
	return 0
}

//go:wasmexport merge
func merge() int32 {
	_ = pdk.OutputJSON(map[string]string{"contentBase64": ""})
	return 0
}
