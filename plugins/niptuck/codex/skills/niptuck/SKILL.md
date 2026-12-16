---
name: niptuck
description: Claim pages of a running app and handle tweaks sent from the Niptuck Chrome extension.
---

Use only the registered Niptuck MCP tools. Use tool search if needed. If `claim` or `wait`
is unavailable, stop and ask the developer to check `/mcp`. For a local development build,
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
