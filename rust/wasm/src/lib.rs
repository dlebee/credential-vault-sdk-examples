//! Starter plugin.wasm in Rust, with Extism's kit `extism-pdk`.
//!
//! Build: `cargo build --release --locked --target wasm32-unknown-unknown`
//!
//! A first-time author can treat this file as the map of cv.plugin.v1:
//! `start` remembers the vault, `ui` draws the tab, `merge` rebuilds the
//! shared export, and every host call is one JSON-RPC message on `cv`.
//! The app calls `start`, `stop`, `ui` and `merge`. This module calls the
//! app through the host function `cv`. Every message is JSON.

use std::collections::BTreeMap;
use std::sync::atomic::{AtomicI64, Ordering};

use base64::Engine;
use extism_pdk::*;
use serde::Deserialize;
use serde_json::{json, Map, Value};

/// The one function the app gives every plugin: send it a JSON-RPC request.
#[host_fn("extism:host/user")]
extern "ExtismHost" {
    fn cv(input: String) -> String;
}

static NEXT_ID: AtomicI64 = AtomicI64::new(1);

const DAEMON: &str = "noted";

#[derive(Deserialize)]
struct StartInput {
    vault: String,
}

#[derive(Deserialize)]
struct UiInput {
    kind: String,
    id: Option<String>,
    name: Option<String>,
    values: Option<Map<String, Value>>,
}

#[derive(Deserialize)]
struct MergeInput {
    files: BTreeMap<String, String>,
}

fn next_id() -> i64 {
    NEXT_ID.fetch_add(1, Ordering::Relaxed)
}

fn set_var(key: &str, value: &str) -> FnResult<()> {
    var::set(key, value)?;
    Ok(())
}

fn get_var(key: &str) -> String {
    var::get::<String>(key).ok().flatten().unwrap_or_default()
}

fn clear_var(key: &str) {
    let _ = var::set(key, "");
}

/// Call the app and return the JSON-RPC result, or an error message.
/// Requests have an id. Notifications (`audit`, `log`) do not.
fn host_request(method: &str, params: Value) -> Result<Value, String> {
    let req = json!({
        "jsonrpc": "2.0",
        "id": next_id(),
        "method": method,
        "params": params,
    });
    let raw = unsafe { cv(req.to_string()) }.map_err(|e| e.to_string())?;
    let reply: Value = serde_json::from_str(&raw).map_err(|e| e.to_string())?;
    if let Some(err) = reply.get("error") {
        let msg = err
            .get("message")
            .and_then(|m| m.as_str())
            .unwrap_or("host error");
        return Err(msg.to_string());
    }
    Ok(reply.get("result").cloned().unwrap_or(Value::Null))
}

/// audit and log are notifications: no id, and the host returns nothing.
fn host_notify(method: &str, params: Value) {
    let note = json!({
        "jsonrpc": "2.0",
        "method": method,
        "params": params,
    });
    let _ = unsafe { cv(note.to_string()) };
}

/// daemon forwards one JSON-RPC call to `noted` on the control socket.
/// The inner call is a complete request (`jsonrpc`, `id`, `method`).
fn daemon_call(method: &str, params: Option<Value>) -> Result<Value, String> {
    let mut call = json!({
        "jsonrpc": "2.0",
        "id": next_id(),
        "method": method,
    });
    if let Some(p) = params {
        call["params"] = p;
    }
    host_request(
        "daemon",
        json!({
            "daemon": DAEMON,
            "call": call,
        }),
    )
}

/// Vault unlocked: remember the name and ask the daemon for status.
/// params is StartParams: vault name, channel addresses, and variables.
#[plugin_fn]
pub fn start(input: String) -> FnResult<String> {
    let parsed: StartInput = serde_json::from_str(&input)?;
    set_var("vault", &parsed.vault)?;
    clear_var("busy");
    match daemon_call("status", None) {
        Ok(st) => {
            if let Some(note) = st.get("note").and_then(|v| v.as_str()) {
                if !note.is_empty() {
                    set_var("note", note)?;
                }
            }
            let vault = st
                .get("vault")
                .and_then(|v| v.as_str())
                .unwrap_or(parsed.vault.as_str());
            set_var("level", "ready")?;
            set_var("status", &format!("noted is up in {vault}"))?;
            host_notify(
                "audit",
                json!({"event": "started", "fields": {"daemon": DAEMON}}),
            );
            host_notify("log", json!({"level": "info", "message": "started noted"}));
        }
        Err(err) => {
            set_var("level", "warning")?;
            set_var("status", &err)?;
        }
    }
    Ok("{}".to_string())
}

/// Vault locked: drop remembered state.
#[plugin_fn]
pub fn stop(_input: String) -> FnResult<String> {
    for key in [
        "vault", "status", "level", "note", "secret", "export", "busy", "tool",
    ] {
        clear_var(key);
    }
    Ok("{}".to_string())
}

/// Draw the tab. The app sends one event; the plugin returns the next
/// whole component tree. Slow work cannot wait here: Check returns a
/// busy view at once, the daemon notifies checkDone, and the app calls
/// ui again with kind notify.
#[plugin_fn]
pub fn ui(input: String) -> FnResult<String> {
    let ev: UiInput = serde_json::from_str(&input)?;
    match ev.kind.as_str() {
        "click" => handle_click(ev.id.as_deref().unwrap_or("")),
        "submit" if ev.id.as_deref() == Some("note-form") => {
            handle_submit(ev.values.as_ref());
        }
        "notify" if ev.name.as_deref() == Some("checkDone") => {
            apply_check(ev.values.as_ref());
        }
        _ => {}
    }
    Ok(view())
}

/// Rebuild notes/all.txt from every vault's per-vault file. `files`
/// maps a vault name to the standard base64 of that vault's export.
#[plugin_fn]
pub fn merge(input: String) -> FnResult<String> {
    let parsed: MergeInput = serde_json::from_str(&input)?;
    let mut body = Vec::new();
    for (_vault, b64) in parsed.files {
        let raw = base64::engine::general_purpose::STANDARD
            .decode(b64.as_bytes())
            .map_err(|e| WithReturnCode::from(Error::msg(e.to_string())))?;
        body.extend(raw);
    }
    let out = json!({
        "contentBase64": base64::engine::general_purpose::STANDARD.encode(body),
    });
    Ok(out.to_string())
}

fn handle_click(id: &str) {
    match id {
        // Ask the daemon to check, then show the busy view. The daemon
        // replies started:true at once and notifies checkDone later.
        "check" => match daemon_call("check", None) {
            Ok(_) => {
                let _ = set_var("busy", "1");
                let _ = set_var("level", "warning");
                let _ = set_var("status", "checking the daemon");
            }
            Err(err) => {
                clear_var("busy");
                let _ = set_var("level", "warning");
                let _ = set_var("status", &err);
            }
        },
        "ask-secret" => {
            // The typed bytes go only to the daemon's secret channel.
            // This plugin sees delivered or cancelled.
            match host_request(
                "askSecret",
                json!({
                    "daemon": DAEMON,
                    "channel": "secret",
                    "reason": "Starter needs a token for the notes daemon",
                    "label": "token",
                }),
            ) {
                Ok(result) => {
                    let text = result
                        .get("result")
                        .and_then(|v| v.as_str())
                        .unwrap_or("cancelled");
                    let _ = set_var("secret", text);
                }
                Err(err) => {
                    let _ = set_var("secret", &err);
                }
            }
        }
        // Write notes/<vault>.txt. The app then calls merge for all.txt.
        "export" => {
            if let Err(err) = write_export() {
                let _ = set_var("export", &err);
            }
        }
        // addTool installs the optional helper named in the manifest.
        "add-tool" => match host_request("addTool", json!({"tool": "helper"})) {
            Ok(_) => {
                let _ = set_var("tool", "added");
            }
            Err(err) => {
                let _ = set_var("tool", &err);
            }
        },
        _ => {}
    }
}

/// Form submit: save the note title on the daemon over control.
fn handle_submit(values: Option<&Map<String, Value>>) {
    let title = values
        .and_then(|m| m.get("note-title"))
        .and_then(|v| v.as_str())
        .unwrap_or("")
        .to_string();
    match daemon_call("setNote", Some(json!({"title": title}))) {
        Ok(_) => {
            let _ = set_var("note", &title);
            let _ = set_var("level", "ready");
            let _ = set_var("status", &format!("saved note {title}"));
        }
        Err(err) => {
            let _ = set_var("level", "warning");
            let _ = set_var("status", &err);
        }
    }
}

/// checkDone arrived: leave the busy view and show the daemon text.
fn apply_check(values: Option<&Map<String, Value>>) {
    clear_var("busy");
    let text = values
        .and_then(|m| m.get("text"))
        .and_then(|v| v.as_str())
        .unwrap_or("noted is up");
    let _ = set_var("level", "ready");
    let _ = set_var("status", text);
}

/// export writes the per-vault file. Content is standard base64.
fn write_export() -> Result<(), String> {
    let vault = get_var("vault");
    if vault.is_empty() {
        return Err("vault is unknown".into());
    }
    let mut note = get_var("note");
    if note.is_empty() {
        note = "untitled".into();
    }
    let body = format!("{note} from {vault}\n");
    host_request(
        "export",
        json!({
            "name": format!("notes/{vault}.txt"),
            "contentBase64": base64::engine::general_purpose::STANDARD.encode(body.as_bytes()),
        }),
    )?;
    let _ = set_var("export", "exported");
    Ok(())
}

/// The busy view is a status plus a progress bar. The ready view is
/// the form, the daemon check, askSecret, export, and the optional tool.
fn view() -> String {
    if get_var("busy") == "1" {
        return json!({
            "stack": [
                {"status": {"level": "warning", "text": "checking the daemon"}},
                {"progress": {"value": 0, "label": "waiting for noted"}}
            ]
        })
        .to_string();
    }
    let mut level = get_var("level");
    if level.is_empty() {
        level = "warning".into();
    }
    let mut status = get_var("status");
    if status.is_empty() {
        status = "noted has not been checked".into();
    }
    let note = get_var("note");
    let mut secret = get_var("secret");
    if secret.is_empty() {
        secret = "no token yet".into();
    }
    let mut exported = get_var("export");
    if exported.is_empty() {
        exported = "no export yet".into();
    }
    let mut tool = get_var("tool");
    if tool.is_empty() {
        tool = "helper is optional".into();
    }
    json!({
        "stack": [
            {"status": {"level": level, "text": status}},
            {"heading": {"value": "Starter"}},
            {"form": {
                "id": "note-form",
                "submitLabel": "Save note",
                "children": [
                    {"field": {"id": "note-title", "kind": "text", "label": "Note title", "value": note}}
                ]
            }},
            {"button": {"id": "check", "label": "Check the daemon"}},
            {"text": {"value": format!("token: {secret}"), "tone": "muted"}},
            {"button": {"id": "ask-secret", "label": "Save a token"}},
            {"text": {"value": exported, "tone": "muted"}},
            {"button": {"id": "export", "label": "Export notes"}},
            {"text": {"value": tool, "tone": "muted"}},
            {"button": {"id": "add-tool", "label": "Add helper"}},
            {"text": {"value": "This vault may reach example.com:443", "tone": "muted"}}
        ]
    })
    .to_string()
}
