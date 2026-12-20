//go:build wasip1

// Recipe: a TCP channel with TLS. start receives the Mac address and the
// client-certificate paths. The tab shows a curl line. The daemon serves
// HTTP on CV_CHANNEL_API_SOCKET; the app pipes the TLS port to that socket.
package main

import (
	"fmt"

	pdk "github.com/extism/go-pdk"
)

func main() {}

//go:wasmexport start
func start() int32 {
	var params struct {
		Channels map[string]struct {
			Address string `json:"address"`
			CA      string `json:"ca"`
			Cert    string `json:"cert"`
			Key     string `json:"key"`
		} `json:"channels"`
	}
	if err := pdk.InputJSON(&params); err != nil {
		pdk.SetError(err)
		return 1
	}
	api := params.Channels["api"]
	curl := fmt.Sprintf("curl --cacert %s --cert %s --key %s %s/", api.CA, api.Cert, api.Key, api.Address)
	pdk.SetVar("curl", []byte(curl))
	_ = pdk.OutputJSON(map[string]any{})
	return 0
}

//go:wasmexport stop
func stop() int32 {
	pdk.SetVar("curl", nil)
	_ = pdk.OutputJSON(map[string]any{})
	return 0
}

//go:wasmexport ui
func ui() int32 {
	curl := string(pdk.GetVar("curl"))
	_ = pdk.OutputJSON(map[string]any{
		"stack": []any{
			map[string]any{"status": map[string]any{"level": "ready", "text": "TLS channel api is open"}},
			map[string]any{"heading": map[string]any{"value": "TCP TLS"}},
			map[string]any{"text": map[string]any{"value": "Call the channel from your terminal:"}},
			map[string]any{"copyLine": map[string]any{"value": curl}},
		},
	})
	return 0
}

//go:wasmexport merge
func merge() int32 {
	_ = pdk.OutputJSON(map[string]string{"contentBase64": ""})
	return 0
}
