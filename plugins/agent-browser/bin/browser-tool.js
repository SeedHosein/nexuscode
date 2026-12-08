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
// Everything here is plugin payload: the nexuscode core never references
// agent-browser by name; it only runs the manifest's tool binary.

"use strict";

const { execFile } = require("child_process");
const MAX_MS = 55000;      // stay under the core's 60s tool cap
const MAX_OUT = 20000;     // keep tool results inside context budgets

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

function trunc(s) {
  if (s.length <= MAX_OUT) return s;
  return s.slice(0, MAX_OUT) + "\n…[output truncated " + (s.length - MAX_OUT) + " chars]";
}

// tokensFrom extracts one CLI invocation from the tool arguments.
function tokensFrom(args) {
  if (args && Array.isArray(args.args) && args.args.length) {
    return args.args.map((t) => String(t));
  }
  let cmd = args && args.cmd;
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

  const timeoutMs = Math.min(
    MAX_MS,
    Math.max(1000, Number(payload.args && payload.args.timeout) || MAX_MS)
  );

  // Prefer a globally installed agent-browser; fall back to npx (caches the
  // package after the first run).
  let bin = "agent-browser";
  let res = await runCli(bin, tokens, timeoutMs);
  if (res.err && res.err.code === "ENOENT") {
    bin = "npx";
    res = await runCli("npx", ["-y", "agent-browser@latest", ...tokens], timeoutMs);
  }

  if (res.err && res.err.killed) {
    emit({ ok: false, error: `agent-browser ${tokens.join(" ")} timed out after ${timeoutMs} ms` });
    return;
  }
  if (res.err) {
    const detail = (res.stderr || res.stdout || res.err.message).trim();
    emit({ ok: false, error: trunc(`agent-browser ${tokens.join(" ")} failed: ${detail || "exit " + res.err.code}`) });
    return;
  }
  const out = (res.stdout || res.stderr).trim();
  emit({ ok: true, result: trunc(out) });
}

main().catch((e) => emit({ ok: false, error: "tool crash: " + (e && e.message) }));
