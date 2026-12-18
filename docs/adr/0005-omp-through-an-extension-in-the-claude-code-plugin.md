# omp support through an extension in the Claude Code plugin

omp installs Niptuck from its Claude Code marketplace and loads the skill and the MCP server from it, but omp doesn't run Claude Code's command hooks. So the plugin folder also ships an omp extension, declared in `package.json` under `omp.extensions`, which omp loads for marketplace installs. The extension runs the same `niptuck hook` commands through the plugin's own launcher. omp sessions are woken the way ADR 0004 already provides for agents without MCP Events: the session runs `niptuck watch` itself. omp delivers a background job's output to an idle session when the job is started with a `notify` pattern, and it has no MCP Events, so an `omp` agentKind gives the claim a listen text that starts the watcher with `timeout: 0` and a `notify` pattern that matches every line. The extension never wakes the session itself.

## Considered Options

- **A separate omp plugin**, like `plugins/opencode`. OpenCode needed its own plugin because it can't read Claude Code plugins. omp can, so a separate plugin would only add a second package to publish, a third copy of the launcher, and a second install route that loads the skill and MCP server twice when both are installed.
- **The extension runs the watcher and posts each line into the session.** This would allow omp-only tweak messages in the transcript and a status line fed by watcher lines. ADR 0004 rejected the same design for OpenCode. It would move waking into code only omp runs, and omp's own background jobs already wake an idle session.
- **MCP Events in omp.** This is the route ADR 0004 prefers. omp doesn't support Events yet, so the watcher stays until it does.
- **The extension fills in the session token on every Niptuck tool call.** That would hide the model's token mistakes in one agent only. The extension keeps the token in omp's compaction summary instead.

## Consequences

- `plugins/niptuck` serves Claude Code, Codex and omp. omp ignores its `hooks/hooks.json`, and Claude Code and Codex ignore its `package.json`.
- The extension shares the plugin's launcher and `checksums.txt`, so the release workflow stamps nothing new for it.
- A session ends as the glossary says, including on omp's `/clear`, even though `/clear` keeps omp's session ID. `/new` ends the session too. A fork (`/fork`, `/btw`, a branch) gets its own session ID, so it neither captures the original session's edits nor releases its claims.
- The extension resolves a subagent's edits to its main session, as the OpenCode plugin does, and runs session-end only for the main agent, because omp also sends `session_shutdown` when it disposes of a subagent.
- omp blocks a tool call when an extension's `tool_call` handler throws or times out, so the extension swallows every hook failure.
- omp-only behaviour stays in the extension: the `/niptuck` command, a status line built from Niptuck's tool results, a check that a tweak the session is working on gets reported before a turn ends, a warning before quitting while a tweak is working, and an ask-to-allow answer for Niptuck's own tools, which a plugin setting can turn off.
