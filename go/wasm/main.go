//go:build wasip1

// Command wasm is the Starter plugin.wasm. It runs sandboxed in the app
// with the Extism ABI: it exports start, stop, ui and merge, and it calls
// the app through the host function cv.
//
// A first-time author can treat this file as the map of cv.plugin.v1:
// start remembers the vault, ui draws the tab, merge rebuilds the shared
// export, and every host call is one JSON-RPC message on cv.
package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"sort"
	"sync/atomic"

	pdk "github.com/extism/go-pdk"
)

const (
	varVault  = "vault"
	varStatus = "status"
	varLevel  = "level"
	varNote   = "note"
	varSecret = "secret"
	varExport = "export"
	varBusy   = "busy"
	varTool   = "tool"

	formID     = "note-form"
	fieldID    = "note-title"
	checkID    = "check"
	secretID   = "ask-secret"
	exportID   = "export"
	addToolID  = "add-tool"
	daemonName = "noted"
)

var nextID atomic.Int64

// cv is the one function the app gives every plugin. The plugin writes a
// JSON-RPC request into Extism memory and reads the reply the same way.
//
//go:wasmimport extism:host/user cv
func cvHost(offset uint64) uint64

func main() {}

// start runs when the vault unlocks. params is StartParams: vault name,
// channel addresses, and any variables the user set.
//
//go:wasmexport start
func start() int32 {
	var params struct {
		Vault string `json:"vault"`
	}
	if err := pdk.InputJSON(&params); err != nil {
		return fail(fmt.Errorf("start params: %w", err))
	}
	pdk.SetVar(varVault, []byte(params.Vault))
	pdk.SetVar(varBusy, nil)
	if err := ping(); err != nil {
		pdk.SetVar(varLevel, []byte("warning"))
		pdk.SetVar(varStatus, []byte(err.Error()))
	}
	if err := pdk.OutputJSON(map[string]any{}); err != nil {
		return fail(err)
	}
	return 0
}

// stop runs when the vault locks. Clear anything kept in Extism vars.
//
//go:wasmexport stop
func stop() int32 {
	for _, key := range []string{varVault, varStatus, varLevel, varNote, varSecret, varExport, varBusy, varTool} {
		pdk.SetVar(key, nil)
	}
	if err := pdk.OutputJSON(map[string]any{}); err != nil {
		return fail(err)
	}
	return 0
}

// ui draws the tab. The app sends one event; the plugin returns the next
// whole component tree. Slow work cannot wait here: Check returns a busy
// view at once, the daemon notifies checkDone, and the app calls ui again.
//
//go:wasmexport ui
func ui() int32 {
	var ev struct {
		Kind   string                     `json:"kind"`
		ID     string                     `json:"id"`
		Name   string                     `json:"name"`
		Values map[string]json.RawMessage `json:"values"`
	}
	if err := pdk.InputJSON(&ev); err != nil {
		return fail(fmt.Errorf("ui params: %w", err))
	}
	switch ev.Kind {
	case "click":
		handleClick(ev.ID)
	case "submit":
		if ev.ID == formID {
			handleSubmit(ev.Values)
		}
	case "notify":
		if ev.Name == "checkDone" {
			applyCheck(ev.Values)
		}
	}
	if err := pdk.OutputJSON(view()); err != nil {
		return fail(err)
	}
	return 0
}

// merge rebuilds notes/all.txt from every vault's per-vault file. files
// maps a vault name to the standard base64 of that vault's export.
//
//go:wasmexport merge
func merge() int32 {
	var params struct {
		Files map[string]string `json:"files"`
	}
	if err := pdk.InputJSON(&params); err != nil {
		return fail(fmt.Errorf("merge params: %w", err))
	}
	names := make([]string, 0, len(params.Files))
	for vault := range params.Files {
		names = append(names, vault)
	}
	sort.Strings(names)
	var body []byte
	for _, vault := range names {
		raw, err := base64.StdEncoding.DecodeString(params.Files[vault])
		if err != nil {
			return fail(fmt.Errorf("merge file %s: %w", vault, err))
		}
		body = append(body, raw...)
	}
	if err := pdk.OutputJSON(map[string]string{
		"contentBase64": base64.StdEncoding.EncodeToString(body),
	}); err != nil {
		return fail(err)
	}
	return 0
}

func handleClick(id string) {
	switch id {
	case checkID:
		if err := startCheck(); err != nil {
			pdk.SetVar(varLevel, []byte("warning"))
			pdk.SetVar(varStatus, []byte(err.Error()))
			pdk.SetVar(varBusy, nil)
			return
		}
		pdk.SetVar(varBusy, []byte("1"))
		pdk.SetVar(varLevel, []byte("warning"))
		pdk.SetVar(varStatus, []byte("checking the daemon"))
	case secretID:
		if err := askSecret(); err != nil {
			pdk.SetVar(varSecret, []byte(err.Error()))
		}
	case exportID:
		if err := writeExport(); err != nil {
			pdk.SetVar(varExport, []byte(err.Error()))
		}
	case addToolID:
		if err := addTool(); err != nil {
			pdk.SetVar(varTool, []byte(err.Error()))
		}
	}
}

func handleSubmit(values map[string]json.RawMessage) {
	title := ""
	if raw, ok := values[fieldID]; ok {
		_ = json.Unmarshal(raw, &title)
	}
	if err := setNote(title); err != nil {
		pdk.SetVar(varLevel, []byte("warning"))
		pdk.SetVar(varStatus, []byte(err.Error()))
		return
	}
	pdk.SetVar(varNote, []byte(title))
	pdk.SetVar(varLevel, []byte("ready"))
	pdk.SetVar(varStatus, []byte("saved note "+title))
}

func applyCheck(values map[string]json.RawMessage) {
	pdk.SetVar(varBusy, nil)
	text := "noted is up"
	if raw, ok := values["text"]; ok {
		var s string
		if json.Unmarshal(raw, &s) == nil && s != "" {
			text = s
		}
	}
	pdk.SetVar(varLevel, []byte("ready"))
	pdk.SetVar(varStatus, []byte(text))
}

func ping() error {
	result, err := daemonCall("status", nil)
	if err != nil {
		return err
	}
	var st struct {
		OK    bool   `json:"ok"`
		Vault string `json:"vault"`
		Note  string `json:"note"`
	}
	if err := json.Unmarshal(result, &st); err != nil {
		return err
	}
	if st.Note != "" {
		pdk.SetVar(varNote, []byte(st.Note))
	}
	text := "noted is up"
	if st.Vault != "" {
		text = "noted is up in " + st.Vault
	}
	pdk.SetVar(varLevel, []byte("ready"))
	pdk.SetVar(varStatus, []byte(text))
	_ = notifyAudit("started", map[string]string{"daemon": daemonName})
	_ = notifyLog("info", "started noted")
	return nil
}

func startCheck() error {
	_, err := daemonCall("check", nil)
	return err
}

func setNote(title string) error {
	_, err := daemonCall("setNote", map[string]string{"title": title})
	return err
}

func writeExport() error {
	vault := string(pdk.GetVar(varVault))
	if vault == "" {
		return fmt.Errorf("vault is unknown")
	}
	note := string(pdk.GetVar(varNote))
	if note == "" {
		note = "untitled"
	}
	body := []byte(note + " from " + vault + "\n")
	_, err := hostRequest("export", map[string]string{
		"name":          "notes/" + vault + ".txt",
		"contentBase64": base64.StdEncoding.EncodeToString(body),
	})
	if err != nil {
		return err
	}
	pdk.SetVar(varExport, []byte("exported"))
	return nil
}

// askSecret asks the app to prompt for a token. The typed bytes go only to
// the daemon's secret channel. This plugin sees delivered or cancelled.
func askSecret() error {
	result, err := hostRequest("askSecret", map[string]string{
		"daemon":  daemonName,
		"channel": "secret",
		"reason":  "Starter needs a token for the notes daemon",
		"label":   "token",
	})
	if err != nil {
		return err
	}
	var out struct {
		Result string `json:"result"`
	}
	if err := json.Unmarshal(result, &out); err != nil {
		return err
	}
	if out.Result != "delivered" && out.Result != "cancelled" {
		return fmt.Errorf("askSecret result %q", out.Result)
	}
	pdk.SetVar(varSecret, []byte(out.Result))
	return nil
}

func addTool() error {
	_, err := hostRequest("addTool", map[string]string{"tool": "helper"})
	if err != nil {
		return err
	}
	pdk.SetVar(varTool, []byte("added"))
	return nil
}

func daemonCall(method string, params any) (json.RawMessage, error) {
	id := nextID.Add(1)
	call := map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"method":  method,
	}
	if params != nil {
		call["params"] = params
	}
	return hostRequest("daemon", map[string]any{
		"daemon": daemonName,
		"call":   call,
	})
}

func hostRequest(method string, params any) (json.RawMessage, error) {
	id := nextID.Add(1)
	req := map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"method":  method,
		"params":  params,
	}
	reply, err := callHost(req)
	if err != nil {
		return nil, err
	}
	var resp struct {
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(reply, &resp); err != nil {
		return nil, err
	}
	if resp.Error != nil {
		return nil, fmt.Errorf("%s", resp.Error.Message)
	}
	return resp.Result, nil
}

func notifyAudit(event string, fields map[string]string) error {
	_, err := callHost(map[string]any{
		"jsonrpc": "2.0",
		"method":  "audit",
		"params":  map[string]any{"event": event, "fields": fields},
	})
	return err
}

func notifyLog(level, message string) error {
	_, err := callHost(map[string]any{
		"jsonrpc": "2.0",
		"method":  "log",
		"params":  map[string]any{"level": level, "message": message},
	})
	return err
}

func callHost(msg any) (json.RawMessage, error) {
	b, err := json.Marshal(msg)
	if err != nil {
		return nil, err
	}
	mem := pdk.AllocateBytes(b)
	out := cvHost(mem.Offset())
	if out == 0 {
		return nil, nil
	}
	found := pdk.FindMemory(out)
	return json.RawMessage(found.ReadBytes()), nil
}

func view() map[string]any {
	if string(pdk.GetVar(varBusy)) == "1" {
		return map[string]any{
			"stack": []any{
				map[string]any{"status": map[string]any{"level": "warning", "text": "checking the daemon"}},
				map[string]any{"progress": map[string]any{"value": 0, "label": "waiting for noted"}},
			},
		}
	}
	level := string(pdk.GetVar(varLevel))
	if level == "" {
		level = "warning"
	}
	status := string(pdk.GetVar(varStatus))
	if status == "" {
		status = "noted has not been checked"
	}
	note := string(pdk.GetVar(varNote))
	secret := string(pdk.GetVar(varSecret))
	if secret == "" {
		secret = "no token yet"
	}
	exported := string(pdk.GetVar(varExport))
	if exported == "" {
		exported = "no export yet"
	}
	tool := string(pdk.GetVar(varTool))
	if tool == "" {
		tool = "helper is optional"
	}
	return map[string]any{
		"stack": []any{
			map[string]any{"status": map[string]any{"level": level, "text": status}},
			map[string]any{"heading": map[string]any{"value": "Starter"}},
			map[string]any{"form": map[string]any{
				"id":          formID,
				"submitLabel": "Save note",
				"children": []any{
					map[string]any{"field": map[string]any{
						"id":    fieldID,
						"kind":  "text",
						"label": "Note title",
						"value": note,
					}},
				},
			}},
			map[string]any{"button": map[string]any{"id": checkID, "label": "Check the daemon"}},
			map[string]any{"text": map[string]any{"value": "token: " + secret, "tone": "muted"}},
			map[string]any{"button": map[string]any{"id": secretID, "label": "Save a token"}},
			map[string]any{"text": map[string]any{"value": exported, "tone": "muted"}},
			map[string]any{"button": map[string]any{"id": exportID, "label": "Export notes"}},
			map[string]any{"text": map[string]any{"value": tool, "tone": "muted"}},
			map[string]any{"button": map[string]any{"id": addToolID, "label": "Add helper"}},
			map[string]any{"text": map[string]any{"value": "This vault may reach example.com:443", "tone": "muted"}},
		},
	}
}

func fail(err error) int32 {
	pdk.SetError(err)
	return 1
}
