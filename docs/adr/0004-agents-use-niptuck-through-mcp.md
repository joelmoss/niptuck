# Agents use Niptuck through an MCP server, woken by MCP Events or a watcher

See the [addendum](#addendum) for Claude Code's Events beta, experimental Codex CLI support and omp.

Niptuck works with any agent and any model, not only Claude Code. Every agent drives it through one MCP server, `niptuck mcp`, whose tools (claim, claims, work, plan, ask, done, decline, queue, undo, undone, release) replace the CLI commands and whose instructions are the one copy of how to handle a tweak. Only the wake-up differs by agent: where the agent supports MCP Events (OpenCode today), the server's `tweaks` event wakes the session; where it doesn't (Claude Code today), the session runs `niptuck watch` as before. The session is identified by a token the bridge mints at its first claim, not by the agent's own session ID: MCP calls don't carry an agent's session ID (only OpenCode sends one), and the token works the same in every agent. Each agent's edit hook links the agent's own session ID to that token after the claim tool runs, so undo capture still records exactly the agent's edits (see ADR 0001).

A prototype confirmed the route in OpenCode 2.5.1 with a free non-Claude model: an idle session woke about 2.7 seconds after a tweak and finished it in about 7, the edit hook matched the session's edits to the token, a server restart resumed from the event cursor without losing a tweak, and a tweak arriving mid-task was handled at the next step and the task then resumed.

## Considered Options

- **A CLI and skill per agent.** What v1 does for Claude Code. Each agent needs its own copy of the instructions and its own shell permission rule, and the model has to quote messages for a shell. Kept only for what must be a command: the watcher, the hooks and the bridge.
- **An OpenCode plugin that wakes the session itself** (running the watcher and posting each line into the session). It works, but only in OpenCode, and duplicates what MCP Events gives every agent that adopts it.
- **The agent's own session ID as the session.** Only OpenCode sends it with MCP calls (`ai.opencode/sessionID`), so other agents would still need the token.
- **MCP Events as the only route.** Claude Code and Codex don't support Events yet, so the watcher stays as the fallback until they do.

## Consequences

- Agents ship as: the Claude Code plugin (MCP server, edit hook, a hook that links the session after a claim, the session-end hook, and a `/niptuck` that claims and starts the watcher), and an OpenCode plugin in this repo, loaded by Git tag with a version range so it updates itself (MCP server, edit hook and `/niptuck`). `/niptuck` takes the same arguments and behaves the same in both. Codex follows once it supports Events.
- `plugins/opencode` carries its own copy of the launcher and `checksums.txt`, since an agent may install only that folder. The release workflow stamps both copies, and `check:consistency` checks they match.
- The CLI keeps only what must be a command or helps diagnose: `bridge`, `watch`, `hook`, `mcp`, `version` and `claims`. The agent commands are removed in the same release.
- Permissions: in Claude Code, the claim tool checks for `mcp__plugin_niptuck_niptuck` (Claude Code's name for the plugin's server, covering all its tools) and `Bash(niptuck watch *)` (an existing `Bash(niptuck *)` covers the second) and offers to add whichever is missing, never removing a rule. The OpenCode plugin allows its own `niptuck_*` tools and nothing else, since they only talk to the local bridge: it turns an ask for them into an allow, so a rule of the user's that denies them still wins.
- The end-to-end stand-in for the agent is an MCP client of `niptuck mcp`, and runs every round trip twice: once woken by the Events stream, once by `niptuck watch`.
- Under Events, OpenCode subscribes through an automation. Ending a stream pauses that automation and tells the session nothing, so the bridge sends a last `claim released` or `claim lost` event first, and the release tool tells the model to delete its subscription.
- An open event stream counts as the session checking in, so an idle session's claims don't lapse.
- OpenCode sessions never exit, so the OpenCode plugin ends a session when it is archived or deleted: it releases the session's claims and ends its capture, as Claude Code's session-end hook does on exit and `/clear`. A session left open keeps its pages until they are released or claimed from another session.
- The link from an agent's own session ID to the token is a file in the state folder, written by the `claimed` hook from the claim tool's result; the bridge never learns the agent's ID. The edit hook then finds the session, or finds none and stops, without contacting the bridge, as ADR 0001's hook must be quick.
- Subagent edits count in both agents. OpenCode runs a subagent in a child session with its own ID, so its edit hook resolves the child to its top-level session before matching the token.
- Delivery is still confirmed in two stages: the event cursor advancing marks a tweak delivered, and `work`, `queue` or `decline` confirm it. Unconfirmed tweaks are sent again as `again:` events.
- An agent with no edit hook still works, but its tweaks record no change, so Undo becomes "Ask the agent to undo".
- The browser names the session's agent ("OpenCode has it").

### Upgrading and updating

- The release that brings this in changes the bridge protocol. On its first start, the new bridge releases every claim held by an old-style session (one keyed by a Claude Code session ID) and drops old lapsed claims; their open tweaks go back to `sent` and reach whichever session claims the page next.
- Sessions still on the old plugin need nothing new: their watcher is refused, prints `bridge updated: run /reload-plugins, then /niptuck <pattern> again` and exits, and `/niptuck` after the reload makes a fresh claim.
- Later protocol changes reach a running MCP server the same way: one left on an older protocol after a newer bridge takes over sends a last `bridge updated` event and answers every tool with the same message, naming its agent's reload step.
- Updates mid-session rely on what already exists: OpenCode reloads its plugin by itself (it checks every 24 hours), and the restarted server resumes the stream from its cursor; Claude Code waits for `/reload-plugins`. The new binary hands over the bridge, the two newest binaries stay for sessions still on the old one, and a change being captured keeps its before copies, since capture lives in the bridge.

## Addendum

Claude Code now offers MCP Events as an opt-in beta. Claude Code 2.1.350 can list events without
declaring the extension on tool calls. The skill lists events before claiming when it can.
If Claude advertises Events or lists them on this connection, `claim` asks the session to
subscribe to `tweaks`. Otherwise it asks Monitor to run `niptuck watch`.
Each session uses one route. Only the Monitor route needs the Bash allow rule.

Codex CLI can handle tweaks during an active turn, so we added an experimental plugin before
Codex can wake an idle session. Its `wait` tool reads the same inbox. Codex handles each batch
and calls `wait` again with the last cursor, even after an empty batch. Listening keeps the
turn open until interrupted, an error occurs or the last claim ends. See
[Codex CLI: listening during a turn](../design.md#codex-cli-listening-during-a-turn).

omp installs the Claude Code plugin from its marketplace but doesn't run Claude Code's hooks.
The plugin folder also ships an omp extension that runs them. omp has no Events, so an omp
session runs `niptuck watch` itself, as decided above. See
[ADR 0005](0005-omp-through-an-extension-in-the-claude-code-plugin.md).
