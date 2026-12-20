package tests

import (
	"encoding/json"
	"path/filepath"
)

// plugin is one starter or recipe under test.
type plugin struct {
	Dir      string
	ID       string
	Owner    string
	Repo     string
	Daemon   string
	Starter  bool
	Channels map[string]channel
	Events   []json.RawMessage
}

type channel struct {
	Address string `json:"address"`
	CA      string `json:"ca,omitempty"`
	Cert    string `json:"cert,omitempty"`
	Key     string `json:"key,omitempty"`
}

func plugins() []plugin {
	tls := channel{
		Address: "https://127.0.0.1:41020",
		CA:      "/tmp/ca.pem",
		Cert:    "/tmp/c.pem",
		Key:     "/tmp/k.pem",
	}
	unixSecret := channel{Address: "/tmp/secret.sock"}
	unixEcho := channel{Address: "/tmp/echo.sock"}

	starterEvents := []json.RawMessage{
		raw(`{"kind":"open"}`),
		raw(`{"kind":"click","id":"check"}`),
		raw(`{"kind":"notify","name":"checkDone","values":{"ok":true,"vault":"prod","text":"noted is up in prod"}}`),
		raw(`{"kind":"submit","id":"note-form","values":{"note-title":"lab"}}`),
		raw(`{"kind":"click","id":"ask-secret"}`),
		raw(`{"kind":"click","id":"export"}`),
		raw(`{"kind":"click","id":"add-tool"}`),
	}

	return []plugin{
		{Dir: "go", ID: "starter-go", Owner: "example", Repo: "cv-starter-go", Daemon: "noted", Starter: true, Channels: map[string]channel{"secret": unixSecret}, Events: starterEvents},
		{Dir: "rust", ID: "starter-rust", Owner: "example", Repo: "cv-starter-rust", Daemon: "noted", Starter: true, Channels: map[string]channel{"secret": unixSecret}, Events: starterEvents},
		{Dir: "typescript", ID: "starter-ts", Owner: "example", Repo: "cv-starter-ts", Daemon: "noted", Starter: true, Channels: map[string]channel{"secret": unixSecret}, Events: starterEvents},
		{Dir: filepath.Join("recipes", "ask-host"), ID: "recipe-ask-host", Owner: "example", Repo: "cv-recipe-ask-host", Daemon: "reciped", Events: []json.RawMessage{
			raw(`{"kind":"open"}`),
			raw(`{"kind":"click","id":"allow"}`),
		}},
		{Dir: filepath.Join("recipes", "tcp-tls"), ID: "recipe-tcp-tls", Owner: "example", Repo: "cv-recipe-tcp-tls", Daemon: "reciped", Channels: map[string]channel{"api": tls}, Events: []json.RawMessage{
			raw(`{"kind":"open"}`),
		}},
		{Dir: filepath.Join("recipes", "unix"), ID: "recipe-unix", Owner: "example", Repo: "cv-recipe-unix", Daemon: "reciped", Channels: map[string]channel{"echo": unixEcho}, Events: []json.RawMessage{
			raw(`{"kind":"open"}`),
		}},
		{Dir: filepath.Join("recipes", "tabs"), ID: "recipe-tabs", Owner: "example", Repo: "cv-recipe-tabs", Daemon: "reciped", Events: []json.RawMessage{
			raw(`{"kind":"open"}`),
		}},
		{Dir: filepath.Join("recipes", "table"), ID: "recipe-table", Owner: "example", Repo: "cv-recipe-table", Daemon: "reciped", Events: []json.RawMessage{
			raw(`{"kind":"open"}`),
			raw(`{"kind":"select","id":"items","rows":["alpha","beta"]}`),
			raw(`{"kind":"click","id":"use"}`),
		}},
		{Dir: filepath.Join("recipes", "store"), ID: "recipe-store", Owner: "example", Repo: "cv-recipe-store", Daemon: "reciped", Events: []json.RawMessage{
			raw(`{"kind":"open"}`),
			raw(`{"kind":"click","id":"save"}`),
		}},
		{Dir: filepath.Join("recipes", "integrate-board"), ID: "recipe-board", Owner: "example", Repo: "cv-recipe-board", Daemon: "reciped", Events: []json.RawMessage{
			raw(`{"kind":"open"}`),
		}},
		{Dir: filepath.Join("recipes", "integrate-feed"), ID: "recipe-feed", Owner: "example", Repo: "cv-recipe-feed", Daemon: "reciped", Events: []json.RawMessage{
			raw(`{"kind":"open"}`),
			raw(`{"kind":"click","id":"peek"}`),
		}},
		{Dir: filepath.Join("recipes", "add-tool"), ID: "recipe-add-tool", Owner: "example", Repo: "cv-recipe-add-tool", Daemon: "reciped", Events: []json.RawMessage{
			raw(`{"kind":"open"}`),
			raw(`{"kind":"click","id":"add-tool"}`),
		}},
	}
}

func raw(s string) json.RawMessage { return json.RawMessage(s) }
