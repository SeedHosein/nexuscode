#!/usr/bin/env node
// agent-browser plugin tool for nexuscode — JSON-stdio protocol:
//   stdin : {"name":"browser","args":{...}}
//   stdout: {"ok":true,"result":"..."}  |  {"ok":false,"error":"..."}
//
// The agent passes one agent-browser command either as
//   {"cmd": ["open", "example.com"]}   (object dialect)
//   {"cmd": "snapshot -i"}             (string dialect)
// or as raw tokens via `nexuscode plugin call agent-browser browser open example.com`
//   -> {"args": ["open", "example.com"]}
//
"use strict";

const { execFile } = require("child_process");

const path = require("path");

const PLUGIN_DIR = path.resolve(__dirname, "..");
const RT = path.join(PLUGIN_DIR, ".runtime");
const RT_AB = path.join(RT, "ab");                     // npm prefix (vendored CLI)
const RT_BIN = path.join(RT_AB, "node_modules", ".bin",
  process.platform === "win32" ? "agent-browser.cmd" : "agent-browser");
const MAX_MS = 55000;                                  // under the core's 60s tool cap
const MAX_OUT = 20000;                                 // keep results inside budgets
function trunc(s) {
  if (s.length <= MAX_OUT) return s;
  return s.slice(0, MAX_OUT) + "\n…[output truncated " + (s.length - MAX_OUT) + " chars]";
}

function readStdin() {
  return new Promise((resolve, reject) => {
    let data = "";
    process.stdin.setEncoding("utf8");
    process.stdin.on("data", (c) => (data += c));
    process.stdin.on("end", () => resolve(data));
    process.stdin.on("error", reject);
  });
}

function emit(obj) {
  process.stdout.write(JSON.stringify(obj) + "\n");
}

// tokensFrom extracts one CLI invocation from the tool arguments.
function tokensFrom(args) {
  if (args && Array.isArray(args.args) && args.args.length) {
    return args.args.map((t) => String(t));
  }
  const cmd = args && args.cmd;
  if (cmd === undefined || cmd === null || cmd === "") return null;
  if (Array.isArray(cmd)) return cmd.map((t) => String(t));
  if (typeof cmd === "string") return cmd.trim().split(/\s+/);
  return null;
}

function runCli(bin, argv, timeoutMs) {
  return new Promise((resolve) => {
    execFile(bin, argv, { timeout: timeoutMs, maxBuffer: 8 * 1024 * 1024 }, (err, stdout, stderr) => {
      resolve({ err, stdout: String(stdout || ""), stderr: String(stderr || "") });
    });
  });
}

async function main() {
  let payload = {};
  try {
    const raw = await readStdin();
    if (raw.trim()) payload = JSON.parse(raw);
  } catch (e) {
    emit({ ok: false, error: "malformed tool payload: " + e.message });
    return;
  }

  const tokens = tokensFrom(payload.args);
  if (!tokens) {
    emit({
      ok: false,
      error:
        'usage: {"cmd":["open","example.com"]} / {"cmd":"snapshot -i"} / ' +
        'plugin call agent-browser browser <tokens…> — run {"cmd":"skills get core"} for the guide',
    });
    return;
  }

  const timeoutMs = Math.min(MAX_MS, Math.max(1000, Number(payload.args && payload.args.timeout) || MAX_MS));

  if (["install", "upgrade"].includes(tokens[0])) {
    emit({ ok: false, error: "Manage dependencies via nexuscode plugin install" });
    return;
  }
  const res = await runCli(RT_BIN, tokens, timeoutMs);
  if (res.err && res.err.code === "ENOENT") {
    emit({ ok: false, error: "Missing agent-browser CLI; reinstall the plugin" });
    return;
  }
  if (res.err && res.err.killed) {
    emit({ ok: false, error: `agent-browser ${tokens.join(" ")} timed out after ${timeoutMs} ms` });
    return;
  }
  // doctor is diagnostic: its exit code signals failing checks, but the text
  // itself is the result the agent asked for.
  if (res.err && tokens[0] !== "doctor" && res.stdout.trim() === "") {
    const detail = (res.stderr || res.stdout || res.err.message).trim();
    emit({ ok: false, error: trunc(`agent-browser ${tokens.join(" ")} failed: ${detail || "exit " + res.err.code}`) });
    return;
  }
  if (res.err && tokens[0] === "doctor") {
    emit({ ok: true, result: trunc((res.stdout || res.stderr).trim()) });
    return;
  }
  const out = (res.stdout || res.stderr).trim();
  emit({ ok: true, result: trunc(out) });
}

main().catch((e) => emit({ ok: false, error: "tool crash: " + (e && e.message) }));
