// Niptuck for OpenCode (ADR 0004). A server plugin with four jobs, each
// handing the real work to the niptuck binary through this plugin's own
// launcher (bin/niptuck, which downloads the binary on first run):
//
// - register Niptuck's MCP server, `niptuck mcp`, whose tools and
//   instructions every agent uses, and whose tweaks event wakes the session;
// - turn OpenCode's tool and session events into `niptuck hook` calls, so
//   Undo records the session's edits: pre-edit before edit, write and patch,
//   claimed after the claim tool, session-end when a session is archived or
//   deleted;
// - allow Niptuck's own tools without asking: they only talk to
//   the local bridge;
// - add /niptuck.
//
// A hook prints nothing and never blocks an edit for long: the binary gives
// up within its own deadline, and the plugin stops waiting after 6 seconds.
import { spawn } from "node:child_process";
import { fileURLToPath } from "node:url";

const windows = process.platform === "win32";
const launcher = fileURLToPath(new URL(windows ? "./bin/niptuck.cmd" : "./bin/niptuck", import.meta.url));

// Keep the launcher as a separate argv entry so the process runner quotes paths with spaces.
// Starting the command with CALL keeps cmd /s from stripping the launcher's opening quote.
export function launcherCommand(path, args, win32 = windows) {
  if (win32) return ["cmd.exe", "/d", "/s", "/c", "call", path, ...args];
  return [path, ...args];
}

// Another server's tools can share our prefix. Only allow the OpenCode tools in internal/cli/mcp.go.
const allowedTools = new Set([
  "niptuck_claim", "niptuck_claims", "niptuck_release", "niptuck_work", "niptuck_plan",
  "niptuck_ask", "niptuck_done", "niptuck_decline", "niptuck_queue", "niptuck_undo", "niptuck_undone",
]);

// The tools whose edits Undo records.
const editTools = new Set(["edit", "write", "patch"]);

// hookWait is how long the plugin waits for a hook: longer than the
// binary's own deadline (4 seconds at most, mid-handover).
const hookWait = 6000;

// hook runs `niptuck hook <name>` with input as JSON on stdin, and resolves
// once it exits (or hookWait passes). It never fails.
function hook(name, input) {
  return new Promise((resolve) => {
    let child;
    try {
      const [file, ...args] = launcherCommand(launcher, ["hook", name]);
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
    child.stdin.end(JSON.stringify({ agent: "opencode", ...input }));
  });
}

// command is what /niptuck asks the session to do: claim, list or release,
// then listen as the claim says. How to handle tweaks is in the MCP
// server's instructions.
function command(args) {
  return `# /niptuck

The developer points at part of their running app in Chrome, writes a **tweak**, and it arrives
here. Niptuck's MCP server (tools \`niptuck_*\`) carries the instructions for handling tweaks:
follow them.

## Arguments: ${args || "(none)"}

- **A URL or pattern**: call \`claim\` with it, passing \`session\` if an earlier claim in this
  conversation returned a token. Relay each warning in one line, then start listening exactly as
  its result says: one automation that subscribes to the \`tweaks\` event.
- **Nothing**: call \`claims\`, show the result in a short list, and stop. Claim nothing.
- **\`release\`, optionally with a pattern**: call \`release\` with this conversation's token (and
  the pattern), say what was released, do what its result says about the automation, and stop.`;
}

export default {
  id: "niptuck",
  async setup(ctx) {
    const directory = ctx.location?.directory;

    // A subagent runs in a child session; its edits are its top-level
    // session's, which is the one linked to the token.
    async function topLevel(sessionID) {
      let id = sessionID;
      for (let i = 0; i < 20; i++) {
        const session = await ctx.session.get({ sessionID: id }).catch(() => undefined);
        if (!session?.parentID) return id;
        id = session.parentID;
      }
      return id;
    }

    await ctx.mcp.transform((editor) => {
      editor.set("niptuck", { type: "local", command: launcherCommand(launcher, ["mcp"]) });
    });

    await ctx.tool.hook("execute.before", async (e) => {
      if (!editTools.has(e.tool)) return;
      await hook("pre-edit", { event: "execute.before", tool: e.tool, sessionID: await topLevel(e.sessionID), directory, input: e.input });
    });

    await ctx.tool.hook("execute.after", async (e) => {
      if (e.tool !== "niptuck_claim" || e.status !== "completed") return;
      await hook("claimed", { event: "execute.after", tool: e.tool, sessionID: await topLevel(e.sessionID), directory, input: e.input, result: e.result });
    });

    await ctx.permission.hook("evaluate", (e) => {
      if (allowedTools.has(e.action) && e.effect === "ask") e.effect = "allow";
    });

    await ctx.command.transform((editor) => {
      editor.add({
        name: "niptuck",
        description: "Claim pages of your running app for this session, so tweaks sent from the Niptuck Chrome extension arrive here and get made.",
        execute: async ({ sessionID, prompt, delivery }) => {
          await ctx.session.prompt({ ...prompt, sessionID, text: command((prompt?.text ?? "").trim()), delivery });
        },
      });
    });

    // Only a session whose own ID was linked (a top-level one) has anything
    // to end; for any other, the hook finds no link and does nothing.
    const stop = new AbortController();
    (async () => {
      try {
        for await (const e of ctx.event.subscribe({ types: ["session.archived", "session.deleted"], signal: stop.signal })) {
          await hook("session-end", { event: e.type, sessionID: e.data.sessionID });
        }
      } catch {
        // The stream ended with the plugin.
      }
    })();
    return () => stop.abort();
  },
};
