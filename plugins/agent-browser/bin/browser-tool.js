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
// ISOLATED RUNTIME: on install / first use this plugin provisions its own copy
// of the vercel-labs agent-browser CLI and its browser download INSIDE the
// installed plugin directory (<plugin>/.runtime). Child processes run with
// HOME pointed at <plugin>/.runtime/home, so state, sockets and the Chrome for
// Testing binary never touch ~/.agent-browser, ~/.cache or the npm cache, and
// removing the plugin removes every byte it downloaded. Nothing needs to be on
// PATH: node + npm are the only prerequisites. Without npm the tool falls back
// to a PATH-installed CLI — still with the HOME-scoped runtime.
//
// Everything here is plugin payload: the nexuscode core never references
// agent-browser by name; it only runs the manifest's tool binary.

"use strict";

const { execFile, spawn, spawnSync, execFileSync } = require("child_process");
const fs = require("fs");
const path = require("path");

const PLUGIN_DIR = path.resolve(__dirname, "..");
const RT = path.join(PLUGIN_DIR, ".runtime");
const RT_AB = path.join(RT, "ab");                     // npm prefix (vendored CLI)
const RT_BIN = path.join(RT_AB, "node_modules", ".bin",
  process.platform === "win32" ? "agent-browser.cmd" : "agent-browser");
const RT_HOME = path.join(RT, "home");                 // scoped HOME for every child
const RT_NPM_CACHE = path.join(RT, "npm-cache");
const RT_STATE = path.join(RT_HOME, ".agent-browser"); // browsers land here
const RT_SOCK = path.join(RT, "sock");                 // short socket dir: unix
                                                       // sockets cap at ~103 bytes
                                                       // and the state dir sits deep
const LOCK = path.join(RT, "setup.lock");
const LOG = path.join(RT, "setup.log");
const READY = path.join(RT, "ready.json");
const MAX_MS = 55000;                                  // under the core's 60s tool cap
const MAX_OUT = 20000;                                 // keep results inside budgets
const LOCK_STALE_MS = 15 * 60 * 1000;

function trunc(s) {
  if (s.length <= MAX_OUT) return s;
  return s.slice(0, MAX_OUT) + "\n…[output truncated " + (s.length - MAX_OUT) + " chars]";
}

function ensureDirs() {
  for (const d of [RT, RT_AB, RT_HOME, RT_NPM_CACHE, RT_SOCK]) fs.mkdirSync(d, { recursive: true });
}

// childEnv scopes HOME so browsers, sockets and caches stay inside .runtime,
// and keeps the daemon socket dir short (deep plugin paths would otherwise
// exceed the ~103-byte unix-socket limit). A user-provided
// AGENT_BROWSER_SOCKET_DIR always wins.
function childEnv(extra) {
  return Object.assign({}, process.env, { HOME: RT_HOME },
    process.env.AGENT_BROWSER_SOCKET_DIR ? {} : { AGENT_BROWSER_SOCKET_DIR: RT_SOCK },
    extra || {});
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
    execFile(bin, argv, { timeout: timeoutMs, maxBuffer: 8 * 1024 * 1024, env: childEnv() }, (err, stdout, stderr) => {
      resolve({ err, stdout: String(stdout || ""), stderr: String(stderr || "") });
    });
  });
}

// --- bootstrap: vendor the CLI + download the browser into .runtime ----------

function sleep(ms) {
  return new Promise((r) => setTimeout(r, ms));
}

function cliOnPath() {
  for (const d of (process.env.PATH || "").split(path.delimiter)) {
    if (!d) continue;
    const cand = path.join(d, process.platform === "win32" ? "agent-browser.cmd" : "agent-browser");
    try { fs.accessSync(cand, fs.constants.X_OK); return cand; } catch (e) { /* keep looking */ }
  }
  return null;
}

function vendorBin() {
  try { fs.accessSync(RT_BIN, fs.constants.X_OK); return RT_BIN; } catch (e) { return null; }
}

function browserReady() {
  // Chrome for Testing lands under <state>/browsers/chrome-<ver>/ — check both
  // layouts so an upgrade that moves the cache still reads as ready.
  for (const base of [path.join(RT_STATE, "browsers"), RT_STATE]) {
    try {
      for (const e of fs.readdirSync(base)) {
        if (/^chrome-/.test(e)) return true;
      }
    } catch (e) { /* dir missing yet */ }
  }
  return false;
}

function lockActive() {
  try {
    const st = fs.statSync(LOCK);
    if (Date.now() - st.mtimeMs > LOCK_STALE_MS) { fs.unlinkSync(LOCK); return false; }
    return true;
  } catch (e) { return false; }
}

function takeLock() {
  try { fs.writeFileSync(LOCK, String(process.pid), { flag: "wx" }); return true; }
  catch (e) { return false; }
}

function dropLock() { try { fs.unlinkSync(LOCK); } catch (e) { /* already gone */ } }

// npmInstall vendors the CLI synchronously (fast — tens of seconds).
function npmInstall() {
  ensureDirs();
  const npm = process.platform === "win32" ? "npm.cmd" : "npm";
  execFileSync(npm,
    ["install", "--prefix", RT_AB, "--no-fund", "--no-audit", "--loglevel", "error", "agent-browser@latest"],
    { env: childEnv({ npm_config_cache: RT_NPM_CACHE }), timeout: 45 * 1000, maxBuffer: 4 * 1024 * 1024, encoding: "utf8" });
}

// browserInstallBg starts the (long) browser download as a detached child so it
// outlives this process and logs to .runtime/setup.log.
function browserInstallBg() {
  ensureDirs();
  fs.writeFileSync(LOG, `[${new Date().toISOString()}] downloading Chrome for Testing into ${RT_STATE}\n`);
  const child = spawn(process.execPath, [__filename, "--browser-install"], {
    detached: true,
    stdio: ["ignore", fs.openSync(LOG, "a"), fs.openSync(LOG, "a")],
    env: childEnv(),
    cwd: RT,
  });
  child.unref();
  return child.pid;
}

// --browser-install mode (runs as the detached child): blocking download.
function browserInstallBlocking() {
  ensureDirs();
  const bin = vendorBin() || cliOnPath();
  if (!bin) process.exit(3);
  const res = spawnSync(bin, ["install"], { env: childEnv(), timeout: 10 * 60 * 1000, maxBuffer: 8 * 1024 * 1024, encoding: "utf8" });
  const out = (res.stdout || "") + (res.stderr || "");
  fs.appendFileSync(LOG, out.slice(-4000) + `\n[${new Date().toISOString()}] browser install exit=${res.status}\n`);
  if (res.status === 0) {
    fs.writeFileSync(READY, JSON.stringify({ browser: true, at: new Date().toISOString() }) + "\n");
    dropLock();
  } else {
    dropLock(); // allow a retry on the next tool call
  }
  process.exit(res.status || 0);
}

// ensureRuntime guarantees a runnable CLI (and optionally the browser) inside
// the plugin runtime. Returns {ok, bin, error?} — never throws.
async function ensureRuntime(waitMs, needBrowser) {
  ensureDirs();
  let bin = vendorBin();
  if (!bin && !lockActive()) {
    if (!takeLock()) return { ok: false, error: "bootstrap lock busy — retry shortly" };
    try {
      npmInstall();
    } catch (e) {
      dropLock();
      bin = cliOnPath();
      if (bin) return { ok: true, bin, degraded: "npm bootstrap failed (" + String(e.message).split("\n")[0] + "); using the PATH CLI — HOME still scoped" };
      return { ok: false, error: "could not vendor agent-browser (npm: " + String(e.message).split("\n")[0] + ") and no CLI on PATH. Install Node.js+npm, or a PATH agent-browser, and retry." };
    }
    dropLock();
    bin = vendorBin();
    if (!bin) return { ok: false, error: "npm bootstrap finished but the CLI is missing under " + RT_AB };
  }
  bin = vendorBin() || cliOnPath();
  if (!bin) return { ok: false, error: "agent-browser CLI not vendored yet (bootstrap in progress) — retry shortly" };

  if (!needBrowser) return { ok: true, bin };

  // Browser: ready → go; otherwise start the download once and let this call
  // poll within its budget; later calls keep polling until it lands.
  if (!browserReady()) {
    if (!lockActive()) {
      if (!takeLock()) return { ok: false, error: "setup lock busy — retry shortly" };
      browserInstallBg();
    }
    const t0 = Date.now();
    while (!browserReady() && Date.now() - t0 < waitMs) await sleep(1500);
    if (!browserReady()) {
      let tail = "";
      try { tail = fs.readFileSync(LOG, "utf8").split("\n").filter(Boolean).slice(-2).join(" | "); } catch (e) { /* fresh */ }
      return {
        ok: false,
        retryable: true,
        error: "browser binary is still downloading into the isolated runtime (" +
          Math.round((Date.now() - t0) / 1000) + "s waited). Every retry continues automatically; see " + LOG + " — " + tail,
      };
    }
  }
  return { ok: true, bin };
}

// --- main dispatch ------------------------------------------------------------

const RUN_CMDS = new Set(["open", "goto", "navigate", "read", "snapshot", "click", "dblclick", "type", "fill",
  "press", "keyboard", "scroll", "scrollintoview", "hover", "focus", "select", "check", "uncheck", "drag",
  "screenshot", "pdf", "download", "record", "find", "get", "is", "eval", "wait", "reload", "back", "forward",
  "close", "set", "cookies", "storage", "network", "session", "state", "tab", "frame", "dialog", "console",
  "errors", "highlight", "trace", "profiler", "vitals", "react", "a11y", "diff", "flow", "auth", "confirm",
  "deny", "webmcp", "pushstate", "mouse"]);
// diagnostics / self-setup commands need the CLI but must not block on the
// browser download — they are exactly how the user inspects or fixes setup.
const SETUP_CMDS = new Set(["doctor", "install", "upgrade", "skills", "dashboard", "mcp", "chat", "profiles"]);

async function main() {
  if (process.argv.includes("--browser-install")) return browserInstallBlocking();
  if (process.argv.includes("--bootstrap")) {
    ensureDirs();
    try {
      if (!vendorBin() && !lockActive() && takeLock()) {
        try { npmInstall(); } finally { dropLock(); }
      }
      console.log("CLI vendored into " + RT_AB);
    } catch (e) {
      console.log("npm bootstrap failed: " + String(e.message).split("\n")[0]);
      return;
    }
    if (browserReady()) {
      console.log("browser already present in " + RT_STATE);
    } else if (!lockActive() && takeLock()) {
      const pid = browserInstallBg();
      console.log("browser download started in background (pid " + pid + "); log: " + LOG);
    } else {
      console.log("browser download already running; log: " + LOG);
    }
    return;
  }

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

  // Setup commands manage .runtime themselves (no browser wait); page commands
  // need the vendored CLI + downloaded browser first.
  let rt;
  if (RUN_CMDS.has(tokens[0])) rt = await ensureRuntime(timeoutMs, true);
  else if (SETUP_CMDS.has(tokens[0])) rt = await ensureRuntime(timeoutMs, false);
  else rt = { ok: true, bin: vendorBin() || cliOnPath() };
  if (!rt.ok) { emit({ ok: false, error: trunc(rt.error) }); return; }
  if (!rt.bin) { emit({ ok: false, error: "no agent-browser CLI available — retry, or install Node.js+npm" }); return; }

  const useVendor = vendorBin() && rt.bin === vendorBin();
  let res = await runCli(useVendor ? RT_BIN : rt.bin, tokens, timeoutMs);
  if (res.err && res.err.code === "ENOENT" && useVendor) {
    res = await runCli("agent-browser", tokens, timeoutMs);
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
  let out = (res.stdout || res.stderr).trim();
  if (rt.degraded) out = "note: " + rt.degraded + "\n" + out;
  emit({ ok: true, result: trunc(out) });
}

main().catch((e) => emit({ ok: false, error: "tool crash: " + (e && e.message) }));
