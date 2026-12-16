// A real development bridge, and the scripted stand-in for an agent that
// drives it through niptuck mcp, woken by the tweaks event or by niptuck
// watch (design.md § Round trips, ADR 0004).
import { execFile, spawn } from "node:child_process";
import { existsSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { createInterface } from "node:readline";
import { freePort } from "./fixture.js";
import { alive, sleep } from "./util.js";

// `npm run e2e` builds it here first.
export const BIN = process.env.NIPTUCK_E2E_BIN ?? resolve(import.meta.dirname, "../../../node_modules/.cache/niptuck-e2e/niptuck");

// What a development bridge's CLI runs with: NIPTUCK_BIN, its own port and
// state folder, and HOME and CLAUDE_CONFIG_DIR inside that folder. None of it
// is inherited, so a test never reaches the live bridge or its sessions, or
// reads the real Claude Code settings. The timing options are Go durations,
// such as "1s", each a test-only knob that only a development build reads:
// - againAfter: the bridge sends an unconfirmed tweak again after that
//   instead of 3 minutes (NIPTUCK_TEST_AGAIN_AFTER);
// - lapseAfter: a session's claims lapse after that without a check-in
//   instead of 10 minutes (NIPTUCK_TEST_LAPSE_AFTER);
// - unwatchedAfter: a session's commands warn "no watcher running" after
//   that without a watcher instead of 60 seconds (NIPTUCK_TEST_UNWATCHED_AFTER);
// - keepResolved: a resolved tweak is deleted that long after resolution
//   instead of 7 days (NIPTUCK_TEST_KEEP_RESOLVED).
const knobs = {
  againAfter: "NIPTUCK_TEST_AGAIN_AFTER",
  lapseAfter: "NIPTUCK_TEST_LAPSE_AFTER",
  unwatchedAfter: "NIPTUCK_TEST_UNWATCHED_AFTER",
  keepResolved: "NIPTUCK_TEST_KEEP_RESOLVED",
};

export async function devBridge(options = {}) {
  if (!existsSync(BIN)) throw new Error(`no niptuck binary at ${BIN}: run npm run e2e, which builds it`);
  const port = await freePort();
  const state = mkdtempSync(join(tmpdir(), "niptuck-e2e-state-"));
  const env = { ...process.env, NIPTUCK_BIN: BIN, NIPTUCK_PORT: String(port), NIPTUCK_STATE_DIR: state, HOME: state, CLAUDE_CONFIG_DIR: join(state, "claude") };
  for (const [option, name] of Object.entries(knobs)) {
    delete env[name];
    if (options[option]) env[name] = options[option];
  }
  delete env.CLAUDE_CODE_SESSION_ID;
  return {
    port,
    state,
    env,
    // Stops the bridge the CLI started, if it's running, keeping its state
    // folder, so the next niptuck command starts it again on the same
    // database: POST /shutdown, then wait for its PID to go. Any niptuck
    // command starts a missing bridge, niptuck watch included, so stop the
    // watcher first to keep it down.
    async shutdown() {
      const file = join(state, "bridge.json");
      if (!existsSync(file)) return;
      const { port: p, pid } = JSON.parse(readFileSync(file, "utf8"));
      await fetch(`http://127.0.0.1:${p}/shutdown`, { method: "POST", headers: { "x-niptuck": "1" } }).catch(() => {});
      for (let i = 0; i < 50 && alive(pid); i++) await sleep(100);
      if (alive(pid)) process.kill(pid, "SIGKILL");
    },
    // The same, then the state folder goes.
    async stop() {
      await this.shutdown();
      rmSync(state, { recursive: true, force: true });
    },
  };
}

// Runs a command and resolves with its stdout; with `input`, that's its
// stdin. A non-zero exit rejects, with stderr in the message.
function run(args, { env, cwd, input }) {
  return new Promise((done, fail) => {
    const child = execFile(BIN, args, { env, cwd }, (err, stdout, stderr) => {
      if (err) fail(new Error(`niptuck ${args.join(" ")} failed (${err.code}): ${stderr.trim() || err.message}`));
      else done(stdout);
    });
    // A command that doesn't read stdin can exit before the write lands: the
    // EPIPE says nothing (its exit, above, does), so it mustn't escape as an
    // uncaught error that fails whichever test is running.
    child.stdin.on("error", (err) => {
      if (err.code !== "EPIPE") fail(err);
    });
    child.stdin.end(input ?? "");
  });
}

// The routes a session can be woken by (ADR 0004): the tweaks event of an
// agent with MCP Events (here named OpenCode, as the browser then says), or
// niptuck watch for one without (Claude Code, under its Monitor).
export const ROUTES = ["events", "watch"];
const NAMES = { events: "OpenCode", watch: "Claude Code" };

// mcpServer starts `niptuck mcp` and speaks JSON-RPC to it over stdio: a
// modern client declaring Events (the events route), or one on the older
// initialize handshake (the watch route).
async function mcpServer({ env, cwd, route }) {
  const proc = spawn(BIN, ["mcp"], { env, cwd, stdio: ["pipe", "pipe", "pipe"] });
  let stderr = "";
  proc.stderr.on("data", (d) => (stderr += d));
  const waiting = new Map();
  const listeners = new Set();
  let id = 0;
  createInterface({ input: proc.stdout }).on("line", (line) => {
    const m = JSON.parse(line);
    if (m.method) {
      for (const l of listeners) l(m);
    } else if (waiting.has(String(m.id))) {
      waiting.get(String(m.id))(m);
      waiting.delete(String(m.id));
    }
  });
  let meta;
  if (route === "events") {
    meta = {
      "io.modelcontextprotocol/protocolVersion": "2026-07-28",
      "io.modelcontextprotocol/clientInfo": { name: "opencode", version: "e2e" },
      "io.modelcontextprotocol/clientCapabilities": { extensions: { "io.modelcontextprotocol/events": {} } },
    };
  }
  const send = (method, params = {}) => {
    id++;
    const p = new Promise((done) => waiting.set(String(id), done));
    proc.stdin.write(JSON.stringify({ jsonrpc: "2.0", id, method, params: meta ? { ...params, _meta: meta } : params }) + "\n");
    return { id, answer: p };
  };
  const server = {
    send,
    async request(method, params) {
      const m = await send(method, params).answer;
      if (m.error) throw new Error(`${method}: ${m.error.code} ${m.error.message} ${JSON.stringify(m.error.data ?? "")}\n${stderr}`);
      return m.result;
    },
    notify(method, params) {
      proc.stdin.write(JSON.stringify({ jsonrpc: "2.0", method, params }) + "\n");
    },
    listen(f) {
      listeners.add(f);
      return () => listeners.delete(f);
    },
    stop() {
      proc.stdin.end();
      proc.kill();
    },
  };
  if (!meta) await server.request("initialize", { protocolVersion: "2025-11-25", capabilities: {}, clientInfo: { name: "claude-code", version: "e2e" } });
  return server;
}

// The stand-in for an agent: a made-up session ID of its own (as an agent
// has, which the hooks see), working in the fixture copy, on one route.
export async function standIn(bridge, { folder, session = `agent-stand-in-${process.pid}`, route = "events" }) {
  const env = { ...bridge.env };
  const server = await mcpServer({ env, cwd: folder, route });
  const watchers = new Set();
  let token = "";
  let cursor = null;
  // tool calls a tool: its text and warnings; a refusal rejects, as a failed
  // command did.
  async function tool(name, args = {}) {
    const r = await server.request("tools/call", { name, arguments: token && name !== "claim" ? { session: token, ...args } : args });
    const [text, ...warnings] = r.content.map((c) => c.text);
    if (r.isError) throw new Error(`${name} failed: ${[...warnings, text].join("\n")}`);
    return { text, warnings };
  }
  // command runs one of the old CLI commands as its tool: what it printed.
  async function command(name, ...args) {
    const n = Number(args[0]);
    const input = {
      claim: () => ({ url: args[0], ...(token ? { session: token } : {}) }),
      release: () => (args[0] ? { pattern: args[0] } : {}),
      work: () => ({ number: n }),
      undo: () => ({ number: n }),
      queue: () => ({ numbers: args.map(Number) }),
      claims: () => ({}),
    }[name]?.() ?? { number: n, message: args[1] };
    return (await tool(name, input)).text;
  }
  const stand = {
    session,
    route,
    // name is how the browser names this session's agent.
    name: NAMES[route],
    get token() {
      return token;
    },
    // A command as its tool, returning what it printed.
    niptuck: (name, ...args) => command(name, ...args),
    // The same with a message on stdin: `-` stands for it, as it did.
    niptuckWith: (input, name, ...args) => command(name, ...args.map((a) => (a === "-" ? input.replace(/\r?\n$/, "") : a))),
    // The tool as this session, resolving with {stdout, stderr}: its text,
    // and its warnings, one line each.
    async tweakBoth(name, ...args) {
      const r = await tool(name, name === "claims" ? { session: token } : {});
      return { stdout: r.text, stderr: r.warnings.map((w) => `${w}\n`).join("") };
    },
    // A case's edit as the agent's edit tool makes it: first the edit hook,
    // with the JSON Claude Code gives it on stdin, then the edit. The hook
    // says nothing, and is quick.
    async edit({ file, find, replace }) {
      const path = join(folder, file);
      const hookInput = {
        session_id: session,
        transcript_path: join(folder, ".transcript.jsonl"),
        cwd: folder,
        permission_mode: "default",
        hook_event_name: "PreToolUse",
        tool_name: "Edit",
        tool_input: { file_path: path, old_string: find, new_string: replace, replace_all: false },
        tool_use_id: "toolu_e2e",
      };
      const began = Date.now();
      const out = await run(["hook", "pre-edit"], { env, cwd: folder, input: JSON.stringify(hookInput) });
      if (out !== "") throw new Error(`niptuck hook pre-edit printed ${JSON.stringify(out)}`);
      if (Date.now() - began > 2000) throw new Error(`niptuck hook pre-edit took ${Date.now() - began} ms`);
      const before = readFileSync(path, "utf8");
      if (!before.includes(find)) throw new Error(`${file} has no ${JSON.stringify(find)} to replace`);
      writeFileSync(path, before.replace(find, replace));
    },
    // The session-end hook, as an agent runs it on exit or /clear.
    async end(reason = "prompt_input_exit") {
      const input = JSON.stringify({ session_id: session, transcript_path: join(folder, ".transcript.jsonl"), cwd: folder, hook_event_name: "SessionEnd", reason });
      const out = await run(["hook", "session-end"], { env, cwd: folder, input });
      if (out !== "") throw new Error(`niptuck hook session-end printed ${JSON.stringify(out)}`);
    },
    // The claim tool, then the hook that links this session's own ID to the
    // token it returns, as both agents' plugins run it. It resolves with the
    // claim's text, then its warnings, one line each.
    async claim(pattern) {
      const r = await tool("claim", { url: pattern, ...(token ? { session: token } : {}) });
      if (!token) {
        token = r.text.match(/Session token: (nt_[a-z0-9]+)/)[1];
        const post = { session_id: session, cwd: folder, hook_event_name: "PostToolUse", tool_name: "mcp__plugin_niptuck_niptuck__claim", tool_input: { url: pattern }, tool_response: [{ type: "text", text: r.text }] };
        const out = await run(["hook", "claimed"], { env, cwd: folder, input: JSON.stringify(post) });
        if (out !== "") throw new Error(`niptuck hook claimed printed ${JSON.stringify(out)}`);
      }
      return [r.text, ...r.warnings].join("\n");
    },
    release: () => command("release"),
    work: (n) => command("work", String(n)),
    done: (n, message) => command("done", String(n), message),

    // What wakes the session, one line per event: a tweaks subscription on
    // the events route, niptuck watch on the watch route. Either way it
    // keeps every line, says when it has ended, and stops.
    watch() {
      const lines = [];
      let stderr = "";
      const waiting = new Set();
      const add = (line) => {
        lines.push(line);
        for (const w of waiting) w();
      };
      let ended;
      const exited = new Promise((done) => (ended = done));
      let stop;
      if (route === "events") {
        const { id, answer } = server.send("events/stream", { name: "tweaks", arguments: { session: token }, cursor });
        const mine = (m) => m.params?._meta?.["io.modelcontextprotocol/subscriptionId"] === id;
        const off = server.listen((m) => {
          if (!mine(m)) return;
          if (m.params.cursor != null) cursor = m.params.cursor;
          if (m.method === "notifications/events/event") add(m.params.data.line);
          if (m.method === "notifications/events/terminated") {
            stderr += `terminated: ${JSON.stringify(m.params.error)}\n`;
            off();
            ended(0);
          }
        });
        answer.then((m) => {
          if (m.error) {
            stderr += `refused: ${JSON.stringify(m.error)}\n`;
            off();
            ended(1);
          }
        });
        stop = () => {
          off();
          server.notify("notifications/cancelled", { requestId: id });
          ended(null);
        };
      } else {
        const proc = spawn(BIN, ["watch", "--session", token], { env, cwd: folder, stdio: ["ignore", "pipe", "pipe"] });
        createInterface({ input: proc.stdout }).on("line", add);
        proc.stderr.on("data", (d) => (stderr += d));
        proc.once("exit", (code) => ended(code));
        stop = () => proc.kill();
      }
      const watcher = {
        lines,
        exited,
        // The first line from `from` on that matches, as its match.
        async line(pattern, { from = 0, timeout = 15_000 } = {}) {
          const find = () => lines.slice(from).map((l) => l.match(pattern)).find(Boolean);
          const found = await new Promise((done) => {
            const finish = (m) => {
              clearTimeout(timer);
              waiting.delete(check);
              done(m);
            };
            const check = () => {
              const m = find();
              if (m) finish(m);
            };
            const timer = setTimeout(() => finish(null), timeout);
            waiting.add(check);
            check();
            exited.then(() => finish(find() ?? null));
          });
          if (!found) throw new Error(`the ${route} watcher had no line matching ${pattern} in ${timeout / 1000} s. It had:\n${lines.join("\n")}\n${stderr}`);
          return found;
        },
        stop() {
          stop();
          watchers.delete(watcher);
        },
      };
      watchers.add(watcher);
      return watcher;
    },

    // Answers the watcher's next `tweak <n> new` line with work.
    async nextTweak(watcher, opts) {
      const [line, n] = await watcher.line(/^tweak (\d+) new: .*/, opts);
      return { number: Number(n), line, brief: await this.work(n) };
    },

    stop() {
      for (const w of watchers) w.stop();
      server.stop();
    },
  };
  return stand;
}
