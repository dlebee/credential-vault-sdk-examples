// Starter plugin.wasm in TypeScript, with Extism's JS kit.
//
// Build:
//   esbuild src/index.ts --bundle --format=cjs --outfile=build/index.js
//   extism-js build/index.js -i src/index.d.ts -o plugin.wasm
//
// A first-time author can treat this file as the map of cv.plugin.v1:
// start remembers the vault, ui draws the tab, merge rebuilds the shared
// export, and every host call is one JSON-RPC message on cv.
// The app calls start, stop, ui and merge. This module calls the app
// through Host.getFunctions().cv. Every message is JSON.

const DAEMON = "noted";
let nextId = 1;

type UiEvent = {
  kind: string;
  id?: string;
  name?: string;
  values?: Record<string, unknown>;
};

// cv is the one function the app gives every plugin. The plugin writes
// a JSON-RPC request into Extism memory and reads the reply the same way.
function callApp(req: object): any {
  const { cv } = Host.getFunctions();
  const mem = Memory.fromString(JSON.stringify(req));
  const offset = cv(mem.offset);
  return JSON.parse(Memory.find(offset).readString());
}

// hostRequest sends a JSON-RPC request (with an id) and returns result.
function hostRequest(method: string, params: object): any {
  const reply = callApp({
    jsonrpc: "2.0",
    id: nextId++,
    method,
    params,
  });
  if (reply.error) {
    throw new Error(reply.error.message || "host error");
  }
  return reply.result;
}

// audit and log are notifications: no id, and the host returns nothing.
function hostNotify(method: string, params: object): void {
  callApp({ jsonrpc: "2.0", method, params });
}

// daemon forwards one JSON-RPC call to noted on the control socket.
// The inner call is a complete request (jsonrpc, id, method).
function daemonCall(method: string, params?: object): any {
  const call: Record<string, unknown> = {
    jsonrpc: "2.0",
    id: nextId++,
    method,
  };
  if (params) {
    call.params = params;
  }
  return hostRequest("daemon", { daemon: DAEMON, call });
}

function getVar(key: string): string {
  return Var.getString(key) || "";
}

function setVar(key: string, value: string): void {
  Var.set(key, value);
}

// start runs when the vault unlocks. params is StartParams: vault name,
// channel addresses, and any variables the user set.
export function start(): number {
  const input = JSON.parse(Host.inputString()) as { vault: string };
  setVar("vault", input.vault);
  setVar("busy", "");
  try {
    const st = daemonCall("status");
    if (st.note) {
      setVar("note", String(st.note));
    }
    const vault = st.vault || input.vault;
    setVar("level", "ready");
    setVar("status", `noted is up in ${vault}`);
    hostNotify("audit", { event: "started", fields: { daemon: DAEMON } });
    hostNotify("log", { level: "info", message: "started noted" });
  } catch (err) {
    setVar("level", "warning");
    setVar("status", String(err));
  }
  Host.outputString("{}");
  return 0;
}

// stop runs when the vault locks. Clear anything kept in Extism vars.
export function stop(): number {
  for (const key of ["vault", "status", "level", "note", "secret", "export", "busy", "tool"]) {
    setVar(key, "");
  }
  Host.outputString("{}");
  return 0;
}

// ui draws the tab. The app sends one event; the plugin returns the next
// whole component tree. Slow work cannot wait here: Check returns a busy
// view at once, the daemon notifies checkDone, and the app calls ui again.
export function ui(): number {
  const ev = JSON.parse(Host.inputString()) as UiEvent;
  if (ev.kind === "click" && ev.id) {
    handleClick(ev.id);
  } else if (ev.kind === "submit" && ev.id === "note-form") {
    handleSubmit(ev.values || {});
  } else if (ev.kind === "notify" && ev.name === "checkDone") {
    applyCheck(ev.values || {});
  }
  Host.outputString(JSON.stringify(view()));
  return 0;
}

// merge rebuilds notes/all.txt from every vault's per-vault file. files
// maps a vault name to the standard base64 of that vault's export.
export function merge(): number {
  const input = JSON.parse(Host.inputString()) as { files: Record<string, string> };
  const names = Object.keys(input.files).sort();
  let body = "";
  for (const vault of names) {
    body += decodeBase64(input.files[vault]);
  }
  Host.outputString(JSON.stringify({ contentBase64: encodeBase64(body) }));
  return 0;
}

function handleClick(id: string): void {
  try {
    if (id === "check") {
      // Ask the daemon to check, then show the busy view. The daemon
      // replies started:true at once and notifies checkDone later.
      daemonCall("check");
      setVar("busy", "1");
      setVar("level", "warning");
      setVar("status", "checking the daemon");
      return;
    }
    if (id === "ask-secret") {
      // askSecret asks the app to prompt for a token. The typed bytes
      // go only to the daemon's secret channel. This plugin sees
      // delivered or cancelled.
      const result = hostRequest("askSecret", {
        daemon: DAEMON,
        channel: "secret",
        reason: "Starter needs a token for the notes daemon",
        label: "token",
      });
      setVar("secret", result.result || "cancelled");
      return;
    }
    if (id === "export") {
      writeExport();
      return;
    }
    if (id === "add-tool") {
      // addTool installs the optional helper named in the manifest.
      hostRequest("addTool", { tool: "helper" });
      setVar("tool", "added");
    }
  } catch (err) {
    if (id === "check") {
      setVar("busy", "");
      setVar("level", "warning");
      setVar("status", String(err));
    } else if (id === "ask-secret") {
      setVar("secret", String(err));
    } else if (id === "export") {
      setVar("export", String(err));
    } else if (id === "add-tool") {
      setVar("tool", String(err));
    }
  }
}

// Form submit: save the note title on the daemon over control.
function handleSubmit(values: Record<string, unknown>): void {
  const title = typeof values["note-title"] === "string" ? (values["note-title"] as string) : "";
  try {
    daemonCall("setNote", { title });
    setVar("note", title);
    setVar("level", "ready");
    setVar("status", `saved note ${title}`);
  } catch (err) {
    setVar("level", "warning");
    setVar("status", String(err));
  }
}

// checkDone arrived: leave the busy view and show the daemon text.
function applyCheck(values: Record<string, unknown>): void {
  setVar("busy", "");
  const text = typeof values.text === "string" && values.text ? values.text : "noted is up";
  setVar("level", "ready");
  setVar("status", text);
}

// export writes the per-vault file notes/<vault>.txt. The app then
// calls merge to rebuild notes/all.txt. Content is standard base64.
function writeExport(): void {
  const vault = getVar("vault");
  if (!vault) {
    throw new Error("vault is unknown");
  }
  const note = getVar("note") || "untitled";
  const body = `${note} from ${vault}\n`;
  hostRequest("export", {
    name: `notes/${vault}.txt`,
    contentBase64: encodeBase64(body),
  });
  setVar("export", "exported");
}

// The busy view is a status plus a progress bar. The ready view is the
// form, the daemon check, askSecret, export, and the optional tool.
function view(): object {
  if (getVar("busy") === "1") {
    return {
      stack: [
        { status: { level: "warning", text: "checking the daemon" } },
        { progress: { value: 0, label: "waiting for noted" } },
      ],
    };
  }
  const level = getVar("level") || "warning";
  const status = getVar("status") || "noted has not been checked";
  const note = getVar("note");
  const secret = getVar("secret") || "no token yet";
  const exported = getVar("export") || "no export yet";
  const tool = getVar("tool") || "helper is optional";
  return {
    stack: [
      { status: { level, text: status } },
      { heading: { value: "Starter" } },
      {
        form: {
          id: "note-form",
          submitLabel: "Save note",
          children: [
            { field: { id: "note-title", kind: "text", label: "Note title", value: note } },
          ],
        },
      },
      { button: { id: "check", label: "Check the daemon" } },
      { text: { value: `token: ${secret}`, tone: "muted" } },
      { button: { id: "ask-secret", label: "Save a token" } },
      { text: { value: exported, tone: "muted" } },
      { button: { id: "export", label: "Export notes" } },
      { text: { value: tool, tone: "muted" } },
      { button: { id: "add-tool", label: "Add helper" } },
      { text: { value: "This vault may reach example.com:443", tone: "muted" } },
    ],
  };
}

// Extism's JS runtime has no Buffer. These helpers keep merge and export
// on standard padded base64, which the protocol requires.
function encodeBase64(text: string): string {
  const bytes = utf8Bytes(text);
  const chars = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";
  let out = "";
  for (let i = 0; i < bytes.length; i += 3) {
    const a = bytes[i];
    const b = i + 1 < bytes.length ? bytes[i + 1] : 0;
    const c = i + 2 < bytes.length ? bytes[i + 2] : 0;
    const n = (a << 16) | (b << 8) | c;
    out += chars[(n >> 18) & 63] + chars[(n >> 12) & 63];
    out += i + 1 < bytes.length ? chars[(n >> 6) & 63] : "=";
    out += i + 2 < bytes.length ? chars[n & 63] : "=";
  }
  return out;
}

function decodeBase64(text: string): string {
  const chars = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";
  const clean = text.replace(/=+$/, "");
  const bytes: number[] = [];
  let buffer = 0;
  let bits = 0;
  for (const ch of clean) {
    const v = chars.indexOf(ch);
    if (v < 0) {
      continue;
    }
    buffer = (buffer << 6) | v;
    bits += 6;
    if (bits >= 8) {
      bits -= 8;
      bytes.push((buffer >> bits) & 0xff);
    }
  }
  return utf8String(bytes);
}

function utf8Bytes(text: string): number[] {
  const out: number[] = [];
  for (let i = 0; i < text.length; i++) {
    let c = text.charCodeAt(i);
    if (c < 0x80) {
      out.push(c);
    } else if (c < 0x800) {
      out.push(0xc0 | (c >> 6), 0x80 | (c & 0x3f));
    } else if (c >= 0xd800 && c <= 0xdbff && i + 1 < text.length) {
      const lo = text.charCodeAt(++i);
      const cp = 0x10000 + ((c & 0x3ff) << 10) + (lo & 0x3ff);
      out.push(0xf0 | (cp >> 18), 0x80 | ((cp >> 12) & 0x3f), 0x80 | ((cp >> 6) & 0x3f), 0x80 | (cp & 0x3f));
    } else {
      out.push(0xe0 | (c >> 12), 0x80 | ((c >> 6) & 0x3f), 0x80 | (c & 0x3f));
    }
  }
  return out;
}

function utf8String(bytes: number[]): string {
  let out = "";
  for (let i = 0; i < bytes.length; ) {
    const b = bytes[i++];
    if (b < 0x80) {
      out += String.fromCharCode(b);
    } else if ((b & 0xe0) === 0xc0) {
      out += String.fromCharCode(((b & 0x1f) << 6) | (bytes[i++] & 0x3f));
    } else if ((b & 0xf0) === 0xe0) {
      out += String.fromCharCode(((b & 0x0f) << 12) | ((bytes[i++] & 0x3f) << 6) | (bytes[i++] & 0x3f));
    } else {
      const cp =
        ((b & 0x07) << 18) |
        ((bytes[i++] & 0x3f) << 12) |
        ((bytes[i++] & 0x3f) << 6) |
        (bytes[i++] & 0x3f);
      const u = cp - 0x10000;
      out += String.fromCharCode(0xd800 + (u >> 10), 0xdc00 + (u & 0x3ff));
    }
  }
  return out;
}
