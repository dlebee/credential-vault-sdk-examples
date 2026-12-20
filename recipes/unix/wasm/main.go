//go:build wasip1

// Recipe: a unix channel. start receives the socket path on the Mac.
// A unix channel has no client certificate; the socket is readable only
// by the user who runs the app.
package main

import (
	pdk "github.com/extism/go-pdk"
)

func main() {}

//go:wasmexport start
func start() int32 {
	var params struct {
		Channels map[string]struct {
			Address string `json:"address"`
		} `json:"channels"`
	}
	if err := pdk.InputJSON(&params); err != nil {
		pdk.SetError(err)
		return 1
	}
	pdk.SetVar("sock", []byte(params.Channels["echo"].Address))
	_ = pdk.OutputJSON(map[string]any{})
	return 0
}

//go:wasmexport stop
func stop() int32 {
	pdk.SetVar("sock", nil)
	_ = pdk.OutputJSON(map[string]any{})
	return 0
}

//go:wasmexport ui
func ui() int32 {
	sock := string(pdk.GetVar("sock"))
	_ = pdk.OutputJSON(map[string]any{
		"stack": []any{
			map[string]any{"status": map[string]any{"level": "ready", "text": "unix channel echo is open"}},
			map[string]any{"heading": map[string]any{"value": "Unix channel"}},
			map[string]any{"copyLine": map[string]any{"value": sock, "label": "socket"}},
		},
	})
	return 0
}

//go:wasmexport merge
func merge() int32 {
	_ = pdk.OutputJSON(map[string]string{"contentBase64": ""})
	return 0
}
