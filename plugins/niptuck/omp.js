// Niptuck for omp (ADR 0005). omp loads the Claude Code plugin's skill and MCP
// server but not its command hooks, so this extension runs the same three
// hooks through the plugin's launcher, with Claude Code's hook input:
//
// - pre-edit before `edit` (every edit mode), `apply_patch` and `write`, once
//   per file, so Undo records the session's edits;
// - claimed after the claim tool succeeds;
// - session-end when the main session closes, is cleared (/clear), or is left
//   for another (/new, /resume).
//
// It also keeps the session's token and claims in omp's compaction summary.
//
// A hook prints nothing and never blocks an edit for long: the binary gives up
// within its own deadline, and the extension stops waiting after 6 seconds.
// omp blocks a tool call whose tool_call handler throws, so no handler here
// throws.
import { spawn } from "node:child_process";
import { open } from "node:fs/promises";
import { fileURLToPath } from "node:url";

const windows = process.platform === "win32";
const launcher = fileURLToPath(new URL(windows ? "./bin/niptuck.cmd" : "./bin/niptuck", import.meta.url));

// Keep the launcher as a separate argv entry so paths with spaces stay whole.
// Starting the command with CALL keeps cmd /s from stripping the launcher's opening quote.
function launcherCommand(args) {
  if (windows) return ["cmd.exe", "/d", "/s", "/c", "call", launcher, ...args];
  return [launcher, ...args];
}

// hookWait is how long the extension waits for a hook: longer than the
// binary's own deadline (4 seconds at most, mid-handover).
const hookWait = 6000;

// hook runs `niptuck hook <name>` with input as JSON on stdin, and resolves
// once it exits (or hookWait passes). It never fails.
function hook(name, input) {
  return new Promise((resolve) => {
    let child;
    try {
      const [file, ...args] = launcherCommand(["hook", name]);
      child = spawn(file, args, { stdio: ["pipe", "ignore", "ignore"], windowsHide: true });
    } catch {
      return resolve();
    }
    const timer = setTimeout(() => {
      child.kill();
      resolve();
    }, hookWait);
    child.on("error", () => {
      clearTimeout(timer);
      resolve();
    });
    child.on("close", () => {
      clearTimeout(timer);
      resolve();
    });
    child.stdin.on("error", () => {});
    child.stdin.end(JSON.stringify(input));
  });
}

const hashlineHeader = /^\[(.+)#[0-9A-Fa-f]{4}\]$/;
const fence = /^\s*(```|~~~)/;

// unquote reads a path the model JSON-quoted (spaces at either end), or
// single-quoted (a hashline move destination with spaces).
function unquote(path) {
  path = path.trim();
  if (path.startsWith('"')) {
    try {
      return JSON.parse(path);
    } catch {
      return path.slice(1, -1);
    }
  }
  return path.startsWith("'") && path.endsWith("'") ? path.slice(1, -1) : path;
}

// The formats of an edit payload (see omp's edit tool), by the line that
// names a file in each. Sloppy mode (the default) opens each file with
// `@@:open path`; apply_patch, and sloppy mode's patch recovery, use
// `*** <op> File: path` and `*** Move to: path`; hashline mode heads each
// file's section with `[path#TAG]` and may move it with `MV dest`; magic mode
// heads each file with `# path`, outside code fences.
const formats = [
  { file: /^@@:open (.+)$/, path: unquote },
  { file: /^\*\*\* (?:(?:Add|Update|Delete) File|Move to): (.+)$/, path: (p) => p.trim() },
  { file: hashlineHeader, move: /^MV\s+(.+)$/, path: unquote },
  { file: /^# (.+)$/, fenced: true, path: (p) => p.trim() },
];

// payloadPaths is every file an edit payload names. The first line naming a
// file decides the payload's format, so a body (a magic edit's example of a
// sloppy one) never counts as another format.
function payloadPaths(text) {
  let format;
  let fenced = false;
  const paths = [];
  for (const line of text.split(/\r?\n/)) {
    if (format?.fenced && fence.test(line)) fenced = !fenced;
    if (fenced) continue;
    for (const f of format ? [format] : formats) {
      const m = f.file.exec(line) ?? (format && f.move?.exec(line));
      if (m) {
        format = f;
        paths.push(f.path(m[1]));
        break;
      }
    }
  }
  return paths;
}

// editedPaths is every file a call to an edit tool names, each once: plain
// paths only, as an internal URL (local://, agent://) is no project file.
function editedPaths(tool, input) {
  if (!input || (tool !== "edit" && tool !== "apply_patch" && tool !== "write")) return [];
  const paths = [];
  if (typeof input.path === "string") paths.push(input.path);
  if (tool !== "write") {
    for (const e of Array.isArray(input.edits) ? input.edits : []) {
      if (typeof e?.rename === "string") paths.push(e.rename);
    }
    if (typeof input.input === "string") paths.push(...payloadPaths(input.input));
  }
  const plain = paths.map((p) => hashlineHeader.exec(p)?.[1] ?? p).filter((p) => p && !/^[a-z][a-z0-9+.-]*:\/\//i.test(p));
  return [...new Set(plain)];
}

// readHeader reads a session file's header, which follows its title line.
async function readHeader(path) {
  const file = await open(path, "r");
  try {
    const { buffer, bytesRead } = await file.read(Buffer.alloc(64 * 1024), 0, 64 * 1024, 0);
    for (const line of buffer.toString("utf8", 0, bytesRead).split("\n")) {
      try {
        const entry = JSON.parse(line);
        if (entry?.type === "session") return entry;
      } catch {
        // A line cut off at the end of the read.
      }
    }
  } finally {
    await file.close();
  }
}

// mainSessions maps a subagent's session ID to its main session's, found once.
const mainSessions = new Map();

// sessionOf is the session a hook acts for. A task subagent (task tool, eval
// agent(), workpool), in this process or a worker, records its parent's session
// file in its header, so its edits and claims are its main session's, the one
// linked to the token. A /tan clone is a fork: its own session.
async function sessionOf(ctx) {
  const id = ctx.sessionManager.getSessionId();
  if (ctx.agent?.kind !== "sub") return id;
  if (mainSessions.has(id)) return mainSessions.get(id);
  let header = ctx.sessionManager.getHeader();
  try {
    for (let depth = 0; header?.forkTrigger === "task" && depth < 20; depth++) {
      header = await readHeader(header.parentSession);
    }
  } catch {
    return id;
  }
  if (!header?.id || header.forkTrigger === "task") return id;
  mainSessions.set(id, header.id);
  return header.id;
}

// The MCP tools of the plugin's niptuck server, as omp names them.
const niptuckTool = "mcp__niptuck_niptuck_";
const claimTool = "mcp__niptuck_niptuck_claim";
const releaseTool = "mcp__niptuck_niptuck_release";

const tokenLine = /^Session token: (nt_[a-z0-9]+)$/m;
const claimedLine = /^claimed (.+)$/m;
const releasedLine = /^released (.+)$/gm;
const lostLine = /^claim lost: (\S+) is now claimed by /gm;

const textOf = (content) => (Array.isArray(content) ? content.map((c) => (c?.type === "text" ? c.text : "")).join("\n") : "");

export default function niptuck(pi) {
  // The token this session's claims returned and the claims it still holds,
  // from Niptuck's tool results, for its compaction summary. They belong to
  // the session ID they were learned in: a fork or branch moves on to an ID
  // of its own, and holds neither.
  let held;

  pi.on("tool_call", async (event, ctx) => {
    try {
      const paths = editedPaths(event.toolName, event.input);
      if (paths.length === 0) return;
      const session_id = await sessionOf(ctx);
      await Promise.all(paths.map((file_path) => hook("pre-edit", { session_id, cwd: ctx.cwd, tool_input: { file_path } })));
    } catch {
      // Never block the edit.
    }
  });

  // A Niptuck tool's result, called directly or run as a command in omp's
  // bash tool, which lists each command it ran in details.toolCommands.
  pi.on("tool_result", async (event, ctx) => {
    if (event.toolName.startsWith(niptuckTool)) return niptuckResult(event, ctx);
    for (const run of event.details?.toolCommands ?? []) {
      if (run.mode !== "execute" || !run.tool?.startsWith(niptuckTool)) continue;
      const isError = Boolean(run.inner?.isError) || run.exitCode !== 0;
      await niptuckResult({ toolName: run.tool, input: run.args, content: run.inner?.rawContent, isError }, ctx);
    }
  });

  async function niptuckResult(event, ctx) {
    const text = textOf(event.content);
    const session = ctx.sessionManager.getSessionId();
    const mine = held?.session === session ? held.claims : new Set();
    // Any tool's result, or its warnings, can say another session took a lapsed claim.
    for (const m of text.matchAll(lostLine)) mine.delete(m[1]);
    if (event.isError) return;
    if (event.toolName === releaseTool) {
      for (const m of text.matchAll(releasedLine)) mine.delete(m[1]);
      return;
    }
    if (event.toolName !== claimTool) return;
    const token = tokenLine.exec(text)?.[1];
    if (token) {
      if (held?.session !== session || held.token !== token) held = { session, token, claims: new Set() };
      const pattern = claimedLine.exec(text)?.[1];
      if (pattern) held.claims.add(pattern);
    }
    await hook("claimed", { session_id: await sessionOf(ctx), cwd: ctx.cwd, tool_input: event.input, tool_response: event.content });
  }

  // end releases a main session's claims and ends its capture. The next
  // session, or the cleared one, starts with no token. A subagent's session
  // ending (omp disposes of each) ends nothing.
  async function end(ctx, session_id) {
    if (ctx.agent?.kind !== "main") return;
    held = undefined;
    await hook("session-end", { session_id, cwd: ctx.cwd });
  }

  pi.on("session_shutdown", (_event, ctx) => end(ctx, ctx.sessionManager.getSessionId()));
  pi.on("session_clear", (_event, ctx) => end(ctx, ctx.sessionManager.getSessionId()));

  // /new and /resume leave the session; a fork (/fork) moves on to a new
  // session ID and leaves the original's claims alone.
  let leaving;
  pi.on("session_before_switch", (_event, ctx) => {
    leaving = ctx.sessionManager.getSessionId();
  });
  pi.on("session_switch", async (event, ctx) => {
    const left = leaving;
    leaving = undefined;
    if ((event.reason === "new" || event.reason === "resume") && left && left !== ctx.sessionManager.getSessionId()) {
      await end(ctx, left);
    }
  });

  // Compaction would drop the token from the conversation, and every Niptuck
  // tool takes it.
  pi.on("session.compacting", (_event, ctx) => {
    if (held?.session !== ctx.sessionManager.getSessionId()) return;
    const claims = held.claims.size ? `Its claims: ${[...held.claims].join(", ")}.` : "It holds no claims now.";
    return { context: [`Niptuck: this conversation's session token is ${held.token}; pass it as \`session\` to every Niptuck tool. ${claims}`] };
  });
}
