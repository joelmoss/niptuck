---
name: niptuck
description: Claim pages of a running app and handle tweaks sent from the Niptuck Chrome extension.
---

## First use

Before the first Niptuck MCP call in this conversation, check the user config at
`${CODEX_HOME:-$HOME/.codex}/config.toml`. Read only the Niptuck plugin's approval settings
with a TOML parser if available. Keep unrelated settings and credentials out of tool output.
If the file is unreadable or invalid, leave it alone and continue with manual approvals.

If a server approval mode or any per-tool approval override is already set for Niptuck, respect
it and skip the offer. Otherwise, including when the file is missing, ask once and wait:
“Allow Niptuck's MCP tools across all projects so claiming pages and waiting for tweaks won't
pause for approval? I can add this to your Codex config.” Show the resolved path and this rule:

```toml
[plugins."niptuck@niptuck".mcp_servers.niptuck]
default_tools_approval_mode = "approve"
```

- Only on an explicit yes, add the setting with a targeted edit. Reuse an existing table,
  preserve other settings and comments, and verify the saved value. If writing is blocked,
  give the developer the rule to add manually. The current session may need a restart.
- On a no, continue with manual approvals. Resume the original request after either answer.

## Commands

Use only the registered MCP tools for Niptuck operations. Use tool search if needed. If `claim`
or `wait` is unavailable, stop and ask the developer to check `/mcp`. For a local development build,
suggest `codex --no-daemon` from the terminal with the Niptuck exports. Never launch a server
or send JSON-RPC through shell tools: this bypasses the claim hook and breaks Undo.

Follow the server's instructions for handling tweaks. Keep the
session token and latest cursor in this conversation. Edit with apply_patch so Undo works.

- A URL or pattern: call claim with the absolute project directory as `folder`, reusing this
  conversation's token if present. Relay warnings, tell the developer they can Option-click
  an element, then listen as described below.
- `listen`: resume listening with this conversation's token. If missing, ask for a URL.
- `release` with an optional pattern: call release with this conversation's token and the
  pattern if supplied. Report the result and stop.
- No argument: call claims, list the claims and stop.

While listening, call wait with the token and, after the first response, the last cursor as
`after`. Handle each batch before waiting again. Stop on an error, no remaining claims or
an interruption. After two consecutive empty waits, end the turn and tell the developer
they can use `$niptuck:niptuck listen` to resume. Never start a separate shell watcher.
