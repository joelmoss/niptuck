// The omp extension (plugins/niptuck, declared in its package.json under
// omp.extensions), run against a fake extension API and handler context.
// Its handlers only turn omp's events into `niptuck hook` calls with Claude
// Code's input; what each hook then does is tested in Go
// (internal/cli/hook_test.go). The extension runs the plugin's launcher, which
// runs NIPTUCK_BIN: here a script that records its arguments and stdin.
import { test } from "node:test";
import assert from "node:assert/strict";
import { chmodSync, mkdtempSync, readdirSync, readFileSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { pathToFileURL } from "node:url";

const pluginDir = resolve(import.meta.dirname, "../../plugins/niptuck");

// bin makes NIPTUCK_BIN a script with this body, in a fresh folder, and
// returns the folder.
function bin(body) {
  const dir = mkdtempSync(join(tmpdir(), "niptuck-omp-"));
  const script = join(dir, "niptuck.sh");
  writeFileSync(script, `#!/bin/sh\n${body(dir)}\n`);
  chmodSync(script, 0o755);
  process.env.NIPTUCK_BIN = script;
  return dir;
}

// recorder makes NIPTUCK_BIN a script that writes "<args>\n<stdin>" to a
// file of its own, and returns a function listing them, sorted so runs
// started together compare in a fixed order.
function recorder() {
  const dir = bin((dir) => `{ printf '%s\\n' "$*"; cat; } > "${dir}/run-$$"`);
  return () =>
    readdirSync(dir)
      .filter((f) => f.startsWith("run-"))
      .map((f) => {
        const [args, ...rest] = readFileSync(join(dir, f), "utf8").split("\n");
        return { args, input: JSON.parse(rest.join("\n")) };
      })
      .sort((a, b) => JSON.stringify(a).localeCompare(JSON.stringify(b)));
}

// load imports the extension the way omp does, from the plugin's package.json,
// and binds it to a fake API whose emit runs the handlers for one event.
async function load() {
  const pkg = JSON.parse(readFileSync(join(pluginDir, "package.json"), "utf8"));
  assert.equal(pkg.omp.extensions.length, 1);
  const { default: factory } = await import(pathToFileURL(join(pluginDir, pkg.omp.extensions[0])));
  const handlers = {};
  await factory({ on: (name, f) => (handlers[name] ??= []).push(f) });
  return async (name, event, ctx) => {
    let result;
    for (const f of handlers[name] ?? []) result = await f({ type: name, ...event }, ctx);
    return result;
  };
}

// session is the part of a handler context the extension reads, for an agent
// of the given kind in a session with this header.
function session({ id = "0001-main", kind = "main", header = { type: "session", id }, cwd = "/dev/ernie" } = {}) {
  return {
    cwd,
    agent: { kind, id: kind === "main" ? "Main" : "Sub", name: kind, depth: kind === "main" ? 0 : 1 },
    sessionManager: { getSessionId: () => id, getHeader: () => header },
  };
}

const edited = (file, id = "0001-main") => ({ args: "hook pre-edit", input: { session_id: id, cwd: "/dev/ernie", tool_input: { file_path: file } } });

test("it runs hook pre-edit once per file an edit names, in every edit mode", async () => {
  const cases = {
    "sloppy, several files": [
      "edit",
      { input: '@@:open src/a.css\n@@:find\na\n@@:rep\nb\n\\@@:open not/a/header.css\n@@:open "src/b c.css"\n@@:find\nx\n@@:after\ny\n@@:open src/a.css\n@@:find\nq\n@@:rep\nr\n' },
      ["src/a.css", "src/b c.css"],
    ],
    "hashline, with a move": [
      "edit",
      { input: "*** Begin Patch\n[src/a.css#1A2B]\nPUT 4.=4:\n+[src/not#ABCD]\n[/abs/b.css#3C4D]\nCUT 1* @fn\nMV \"lib/new name.css\"\n*** End Patch\n" },
      ["/abs/b.css", "lib/new name.css", "src/a.css"],
    ],
    apply_patch: [
      "apply_patch",
      { input: "*** Begin Patch\n*** Add File: new.css\n+a\n*** Update File: old.css\n*** Move to: moved.css\n@@\n-a\n+b\n*** Delete File: gone.css\n*** End Patch\n" },
      ["gone.css", "moved.css", "new.css", "old.css"],
    ],
    replace: ["edit", { path: "src/a.css", old_string: "a", new_string: "b" }, ["src/a.css"]],
    patch: ["edit", { path: "src/a.css", edits: [{ op: "update", diff: "-a\n+b" }, { rename: "src/b.css" }] }, ["src/a.css", "src/b.css"]],
    magic: [
      "edit",
      { input: "# src/a.py\n- In `f()`, add:\n```\n# a comment, not a file\n```\n# src/b.py\n- Rename x.\n" },
      ["src/a.py", "src/b.py"],
    ],
    "magic, describing a sloppy edit": [
      "edit",
      { input: "# docs/edits.md\n- Add this example:\n```text\n@@:open src/example.js\n@@:find\na\n```\n" },
      ["docs/edits.md"],
    ],
    "write, a copied hashline header": ["write", { path: "[src/a.css#1A2B]", content: "a" }, ["src/a.css"]],
    "write, an internal URL": ["write", { path: "local://notes.md", content: "a" }, []],
  };
  for (const [name, [tool, input, files]] of Object.entries(cases)) {
    const runs = recorder();
    const emit = await load();
    assert.equal(await emit("tool_call", { toolName: tool, toolCallId: "c1", input }, session()), undefined, name);
    assert.deepEqual(runs(), files.map((f) => edited(f)), name);
  }
});

// sessionFile writes a session file as omp does: a title line, then the
// header, then entries.
function sessionFile(dir, name, header) {
  const path = join(dir, `${name}.jsonl`);
  const title = { type: "title", v: 1, title: "a title", pad: " ".repeat(120) };
  writeFileSync(path, [title, { type: "session", version: 3, ...header }, { type: "model_change", id: "2e7b8487" }].map((e) => JSON.stringify(e)).join("\n") + "\n");
  return path;
}

test("a task subagent's edits, however deep, are its main session's", async () => {
  const dir = mkdtempSync(join(tmpdir(), "niptuck-omp-sessions-"));
  const main = sessionFile(dir, "2026-12-18T11-27-15-253Z_0001-main", { id: "0001-main", cwd: "/dev/ernie" });
  const sub = sessionFile(dir, "Sub", { id: "0002-sub", parentSession: main, forkTrigger: "task" });
  const runs = recorder();
  const emit = await load();
  const header = { type: "session", id: "0003-nested", parentSession: sub, forkTrigger: "task" };
  await emit("tool_call", { toolName: "write", toolCallId: "c1", input: { path: "a.css" } }, session({ id: "0003-nested", kind: "sub", header }));
  assert.deepEqual(runs(), [edited("a.css", "0001-main")]);
});

test("a /tan clone, or a subagent whose main session can't be read, keeps its own session", async () => {
  const runs = recorder();
  const emit = await load();
  const headers = {
    "0004-tan": { type: "session", id: "0004-tan", parentSession: "/no/such/main.jsonl", forkTrigger: "tan" },
    "0005-sub": { type: "session", id: "0005-sub", parentSession: "/no/such/main.jsonl", forkTrigger: "task" },
  };
  for (const [id, header] of Object.entries(headers)) {
    await emit("tool_call", { toolName: "write", toolCallId: "c1", input: { path: "a.css" } }, session({ id, kind: "sub", header }));
  }
  assert.deepEqual(runs(), [edited("a.css", "0004-tan"), edited("a.css", "0005-sub")]);
});

const claimResult = (pattern, token = "nt_abc") => [
  { type: "text", text: `claimed ${pattern}\nSession token: ${token}\n\nTo listen for tweaks, run …` },
  { type: "text", text: "allow rule missing: …" },
];

test("it runs hook claimed after a successful claim, as the main session", async () => {
  const runs = recorder();
  const emit = await load();
  const input = { url: "https://ernie.localhost/*" };
  const content = claimResult("https://ernie.localhost/*");
  await emit("tool_result", { toolName: "mcp__niptuck_niptuck_claim", toolCallId: "c1", input, content, isError: false }, session());
  await emit("tool_result", { toolName: "mcp__niptuck_niptuck_claim", toolCallId: "c2", input, content: [{ type: "text", text: "overlaps" }], isError: true }, session());
  await emit("tool_result", { toolName: "mcp__niptuck_niptuck_claims", toolCallId: "c3", input: {}, content, isError: false }, session());
  const sub = { type: "session", id: "0006-sub", parentSession: "/no/such/main.jsonl", forkTrigger: "tan" };
  await emit("tool_result", { toolName: "mcp__niptuck_niptuck_claim", toolCallId: "c4", input, content, isError: false }, session({ id: "0006-sub", kind: "sub", header: sub }));
  assert.deepEqual(runs(), [
    { args: "hook claimed", input: { session_id: "0001-main", cwd: "/dev/ernie", tool_input: input, tool_response: content } },
    { args: "hook claimed", input: { session_id: "0006-sub", cwd: "/dev/ernie", tool_input: input, tool_response: content } },
  ]);
});

// omp can run MCP tools as commands in its bash tool. Its result then lists
// each command it ran in details.toolCommands (shape recorded from omp 19.8),
// and the extension treats each run like a direct call.
test("it treats Niptuck's tools run as bash commands like direct calls", async () => {
  const runs = recorder();
  const emit = await load();
  const run = (tool, args, rawContent, { isError = false, exitCode = 0, mode = "execute" } = {}) => ({
    tool,
    mode,
    exitCode,
    ...(mode === "execute" && { args, inner: { serverName: "niptuck:niptuck", mcpToolName: tool.slice(21), isError, rawContent } }),
  });
  const bash = (command, ...toolCommands) =>
    emit("tool_result", { toolName: "bash", toolCallId: "b1", input: { command }, content: [{ type: "text", text: "…" }], details: { toolCommands }, isError: false }, session());
  const a = "https://a.localhost/*";
  await bash("mcp__niptuck_niptuck_claim --help", run("mcp__niptuck_niptuck_claim", {}, [], { mode: "help" }));
  await bash(`mcp__niptuck_niptuck_claim '${a}'`, run("mcp__niptuck_niptuck_claim", { url: a }, claimResult(a)));
  await bash("mcp__niptuck_niptuck_claim 'x'", run("mcp__niptuck_niptuck_claim", { url: "x" }, [{ type: "text", text: "overlaps" }], { isError: true, exitCode: 1 }));
  await bash("mcp__other_claim 'y'", run("mcp__other_claim", { url: "y" }, claimResult("y", "nt_other")));
  assert.deepEqual(runs(), [{ args: "hook claimed", input: { session_id: "0001-main", cwd: "/dev/ernie", tool_input: { url: a }, tool_response: claimResult(a) } }]);
  const compact = async () => (await emit("session.compacting", { sessionId: "0001-main", messages: [] }, session()))?.context?.join("\n");
  assert.match(await compact(), /nt_abc.*https:\/\/a\.localhost/s);
  await bash("mcp__niptuck_niptuck_release", run("mcp__niptuck_niptuck_release", {}, [{ type: "text", text: `released ${a}\n` }]));
  assert.doesNotMatch(await compact(), /a\.localhost/);
});

test("compaction keeps the session token and the claims it still holds", async () => {
  recorder();
  const emit = await load();
  const compact = async () => (await emit("session.compacting", { sessionId: "0001-main", messages: [] }, session()))?.context?.join("\n");
  assert.equal(await compact(), undefined, "no claim, nothing to keep");
  for (const pattern of ["https://a.localhost/*", "https://b.localhost/*", "https://c.localhost/*"]) {
    await emit("tool_result", { toolName: "mcp__niptuck_niptuck_claim", toolCallId: "c1", input: { url: pattern }, content: claimResult(pattern), isError: false }, session());
  }
  const release = (text) => emit("tool_result", { toolName: "mcp__niptuck_niptuck_release", toolCallId: "c2", input: {}, content: [{ type: "text", text }], isError: false }, session());
  await release("released https://a.localhost/*\nWhen this session has no claims left, stop …");
  let kept = await compact();
  assert.match(kept, /nt_abc/);
  assert.match(kept, /https:\/\/b\.localhost\/\*/);
  assert.match(kept, /https:\/\/c\.localhost\/\*/);
  assert.doesNotMatch(kept, /a\.localhost/);
  const lost = [{ type: "text", text: "brief" }, { type: "text", text: "claim lost: https://b.localhost/* is now claimed by the session in /dev/bert: leave its tweaks to that session, or …" }];
  await emit("tool_result", { toolName: "mcp__niptuck_niptuck_work", toolCallId: "c3", input: {}, content: lost, isError: false }, session());
  kept = await compact();
  assert.doesNotMatch(kept, /b\.localhost/, "another session took it");
  assert.match(kept, /https:\/\/c\.localhost\/\*/);
  await release("released https://c.localhost/*\n");
  kept = await compact();
  assert.match(kept, /nt_abc/, "a later claim takes the same token");
  assert.doesNotMatch(kept, /localhost/);
});

test("a branch or fork, with a session ID of its own, keeps no token through compaction", async () => {
  recorder();
  const emit = await load();
  let id = "0001-main";
  const ctx = session();
  ctx.sessionManager.getSessionId = () => id;
  await emit("tool_result", { toolName: "mcp__niptuck_niptuck_claim", toolCallId: "c1", input: {}, content: claimResult("https://a.localhost/*"), isError: false }, ctx);
  id = "0009-branch";
  await emit("session_branch", { reason: "btw" }, ctx);
  assert.equal(await emit("session.compacting", { sessionId: id, messages: [] }, ctx), undefined);
});

const ended = (id) => ({ args: "hook session-end", input: { session_id: id, cwd: "/dev/ernie" } });

test("it runs hook session-end when the main session closes, and not when a subagent's does", async () => {
  const runs = recorder();
  const emit = await load();
  await emit("session_shutdown", {}, session({ id: "0007-sub", kind: "sub", header: { type: "session", id: "0007-sub", parentSession: "/no/such/main.jsonl", forkTrigger: "task" } }));
  await emit("session_shutdown", {}, session());
  assert.deepEqual(runs(), [ended("0001-main")]);
});

test("/clear ends the session and forgets its token, though omp keeps the session ID", async () => {
  const runs = recorder();
  const emit = await load();
  await emit("tool_result", { toolName: "mcp__niptuck_niptuck_claim", toolCallId: "c1", input: {}, content: claimResult("https://a.localhost/*"), isError: false }, session());
  await emit("session_clear", {}, session());
  assert.deepEqual(runs().filter((r) => r.args === "hook session-end"), [ended("0001-main")]);
  assert.equal(await emit("session.compacting", { sessionId: "0001-main", messages: [] }, session()), undefined);
});

test("/new and /resume end the session they leave; /fork doesn't", async () => {
  for (const [reason, end] of [["new", true], ["resume", true], ["fork", false]]) {
    const runs = recorder();
    const emit = await load();
    let id = "0001-main";
    const ctx = session();
    ctx.sessionManager.getSessionId = () => id;
    await emit("tool_result", { toolName: "mcp__niptuck_niptuck_claim", toolCallId: "c1", input: {}, content: claimResult("https://a.localhost/*"), isError: false }, ctx);
    await emit("session_before_switch", { reason }, ctx);
    id = "0008-next";
    await emit("session_switch", { reason, previousSessionFile: "/sessions/0001-main.jsonl" }, ctx);
    assert.deepEqual(runs().filter((r) => r.args === "hook session-end"), end ? [ended("0001-main")] : [], reason);
    assert.equal(await emit("session.compacting", { sessionId: id, messages: [] }, ctx), undefined, `${reason}: the next session has no token yet`);
  }
});

test("a hook that fails, or an extension context that throws, never blocks the edit", async () => {
  const emit = await load();
  const call = { toolName: "edit", toolCallId: "c1", input: { path: "a.css", old_string: "a", new_string: "b" } };
  bin(() => "echo oops; echo worse >&2; exit 2");
  assert.equal(await emit("tool_call", call, session()), undefined);
  process.env.NIPTUCK_BIN = "/no/such/niptuck";
  assert.equal(await emit("tool_call", call, session()), undefined);
  const broken = session();
  broken.sessionManager.getSessionId = () => {
    throw new Error("no session");
  };
  assert.equal(await emit("tool_call", call, broken), undefined);
});

test("a hook that hangs stops holding up the edit after a few seconds", async () => {
  bin(() => "exec sleep 30");
  const emit = await load();
  const started = Date.now();
  assert.equal(await emit("tool_call", { toolName: "write", toolCallId: "c1", input: { path: "a.css" } }, session()), undefined);
  assert.ok(Date.now() - started < 10_000);
});

test("it ignores tools that don't edit files", async () => {
  const runs = recorder();
  const emit = await load();
  for (const [tool, input] of [["read", { path: "a.css" }], ["bash", { command: "echo > a.css" }], ["ast_edit", { path: "a.css" }], ["mcp__niptuck_niptuck_work", { n: 1 }]]) {
    await emit("tool_call", { toolName: tool, toolCallId: "c1", input }, session());
  }
  assert.deepEqual(runs(), []);
});
