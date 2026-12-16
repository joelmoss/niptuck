// The OpenCode plugin (plugins/opencode), wired into a fake plugin context.
// Its hooks only turn OpenCode's events into `niptuck hook` calls; what each
// hook then does is tested in Go (cmd/niptuck/hook_test.go). So these tests
// check the wiring: each integration point calls the right command with
// OpenCode's input. The plugin runs its own launcher, which runs NIPTUCK_BIN:
// here a script that records its arguments and stdin.
import { test } from "node:test";
import assert from "node:assert/strict";
import { chmodSync, mkdtempSync, readdirSync, readFileSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { launcherCommand } from "../../plugins/opencode/index.js";

const pluginDir = fileURLToPath(new URL("../../plugins/opencode/", import.meta.url));
const launcher = join(pluginDir, "bin", "niptuck");

// recorder makes NIPTUCK_BIN a script that writes "<args>\n<stdin>" to a
// file of its own in a fresh folder, and returns a function listing them.
function recorder() {
  const dir = mkdtempSync(join(tmpdir(), "niptuck-opencode-"));
  const script = join(dir, "record.sh");
  writeFileSync(script, `#!/bin/sh\n{ printf '%s\\n' "$*"; cat; } > "${dir}/run-$$"\n`);
  chmodSync(script, 0o755);
  process.env.NIPTUCK_BIN = script;
  return () =>
    readdirSync(dir)
      .filter((f) => f.startsWith("run-"))
      .map((f) => {
        const [args, ...rest] = readFileSync(join(dir, f), "utf8").split("\n");
        const stdin = rest.join("\n");
        return { args, input: stdin ? JSON.parse(stdin) : null };
      });
}

// fakeContext is the part of OpenCode's plugin context the plugin uses,
// recording what the plugin registers. Sessions: ID to parent ID.
function fakeContext(sessions = {}) {
  const hooks = {};
  const registered = { mcp: {}, commands: [], prompts: [] };
  const events = [];
  let wake;
  const ctx = {
    location: { directory: "/dev/ernie" },
    mcp: { transform: async (f) => f({ set: (name, config) => (registered.mcp[name] = config) }) },
    command: { transform: async (f) => f({ add: (c) => registered.commands.push(c) }) },
    tool: { hook: async (name, f) => (hooks[`tool.${name}`] = f) },
    permission: { hook: async (name, f) => (hooks[`permission.${name}`] = f) },
    session: {
      get: async ({ sessionID }) => ({ id: sessionID, parentID: sessions[sessionID] }),
      prompt: async (input) => registered.prompts.push(input),
    },
    event: {
      subscribe: ({ types, signal }) => ({
        async *[Symbol.asyncIterator]() {
          while (!signal?.aborted) {
            while (events.length) {
              const e = events.shift();
              if (types.includes(e.type)) yield e;
            }
            await new Promise((resolve) => (wake = resolve));
          }
        },
      }),
    },
  };
  const emit = (e) => {
    events.push(e);
    wake?.();
  };
  return { ctx, hooks, registered, emit };
}

async function load(sessions) {
  const { default: plugin } = await import(join(pluginDir, "index.js"));
  const fake = fakeContext(sessions);
  const cleanup = await plugin.setup(fake.ctx);
  return { plugin, ...fake, cleanup };
}

test("it is the niptuck plugin", async () => {
  const { plugin, cleanup } = await load();
  assert.equal(plugin.id, "niptuck");
  cleanup?.();
});

test("it registers the niptuck MCP server, run through its launcher", async () => {
  const { registered, cleanup } = await load();
  assert.deepEqual(registered.mcp.niptuck, { type: "local", command: [launcher, "mcp"] });
  cleanup?.();
});

test("Windows keeps a spaced launcher path as one argument to cmd's call for MCP and hooks", () => {
  const path = String.raw`C:\Users\Jo Moss\plugins\niptuck\bin\niptuck.cmd`;
  for (const args of [["mcp"], ["hook", "pre-edit"]]) {
    assert.deepEqual(launcherCommand(path, args, true), ["cmd.exe", "/d", "/s", "/c", "call", path, ...args]);
  }
});

test("it runs hook pre-edit before edit, write and patch, as the top-level session", async () => {
  const runs = recorder();
  const { hooks, cleanup } = await load({ ses_child: "ses_root" });
  const before = { tool: "patch", sessionID: "ses_child", input: { patchText: "*** Begin Patch\n*** Update File: a.css\n" } };
  await hooks["tool.execute.before"](before);
  await hooks["tool.execute.before"]({ tool: "read", sessionID: "ses_root", input: { path: "a.css" } });
  assert.deepEqual(runs(), [
    {
      args: "hook pre-edit",
      input: { agent: "opencode", event: "execute.before", tool: "patch", sessionID: "ses_root", directory: "/dev/ernie", input: before.input },
    },
  ]);
  cleanup?.();
});

test("it runs hook claimed after the claim tool", async () => {
  const runs = recorder();
  const { hooks, cleanup } = await load();
  const result = { output: "claimed https://ernie.localhost/*\nSession token: nt_abc\n" };
  await hooks["tool.execute.after"]({ tool: "niptuck_claim", sessionID: "ses_root", status: "completed", input: { url: "https://ernie.localhost" }, result });
  await hooks["tool.execute.after"]({ tool: "niptuck_work", sessionID: "ses_root", status: "completed", input: {}, result: {} });
  assert.deepEqual(runs(), [
    {
      args: "hook claimed",
      input: { agent: "opencode", event: "execute.after", tool: "niptuck_claim", sessionID: "ses_root", directory: "/dev/ernie", input: { url: "https://ernie.localhost" }, result },
    },
  ]);
  cleanup?.();
});

test("it runs hook session-end when a session is archived or deleted", async () => {
  const runs = recorder();
  const { emit, cleanup } = await load();
  emit({ type: "session.archived", data: { sessionID: "ses_a" } });
  emit({ type: "session.deleted", data: { sessionID: "ses_b" } });
  for (let i = 0; i < 100 && runs().length < 2; i++) await new Promise((r) => setTimeout(r, 20));
  const got = runs().sort((x, y) => x.input.sessionID.localeCompare(y.input.sessionID));
  assert.deepEqual(got, [
    { args: "hook session-end", input: { agent: "opencode", event: "session.archived", sessionID: "ses_a" } },
    { args: "hook session-end", input: { agent: "opencode", event: "session.deleted", sessionID: "ses_b" } },
  ]);
  cleanup?.();
});

test("it allows Niptuck's own tools without asking, and nothing else", async () => {
  const { hooks, cleanup } = await load();
  async function evaluate(action, effect = "ask") {
    const event = { action, resources: ["*"], effect };
    await hooks["permission.evaluate"](event);
    return event.effect;
  }
  for (const name of ["claim", "claims", "release", "work", "plan", "ask", "done", "decline", "queue", "undo", "undone"]) {
    assert.equal(await evaluate(`niptuck_${name}`), "allow", name);
  }
  for (const action of ["shell", "niptuck_wait", "niptuck_other_work", "niptuck_claim_extra"]) {
    assert.equal(await evaluate(action), "ask", action);
  }
  assert.equal(await evaluate("niptuck_work", "deny"), "deny");
  cleanup?.();
});

test("/niptuck prompts the session to claim, list or release", async () => {
  const { registered, cleanup } = await load();
  const niptuck = registered.commands.find((c) => c.name === "niptuck");
  assert.ok(niptuck, "no /niptuck command");
  await niptuck.execute({ sessionID: "ses_root", prompt: { text: "https://ernie.localhost" }, delivery: "steer" });
  const [p] = registered.prompts;
  assert.equal(p.sessionID, "ses_root");
  assert.equal(p.delivery, "steer");
  assert.match(p.text, /Arguments: https:\/\/ernie\.localhost/);
  assert.match(p.text, /call `claim`/);
  cleanup?.();
});
