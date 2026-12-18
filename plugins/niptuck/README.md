# Niptuck

Point at any element of your running web app in Chrome, describe a tweak, and the agent
session that claimed the page makes the change. You follow it in a card pinned to the element,
and you can undo it. It works with any web app, without changes to the app.

The Claude Code and experimental Codex CLI plugins share an MCP server (`niptuck mcp`) and a
launcher that fetches the `niptuck` binary, including the Chrome extension. Each plugin has a
skill and hooks that link a session to its claim and record changes for Undo.
OpenCode has [its own plugin](https://github.com/joelmoss/niptuck/tree/main/plugins/opencode).

In Claude Code, run `/plugin marketplace add joelmoss/niptuck`, then `/plugin install niptuck@niptuck`.
In omp, run `omp plugin marketplace add joelmoss/niptuck`, then `omp plugin install niptuck@niptuck`:
its extension (`omp.js`) runs the same hooks.
For Codex CLI, see the [installation and hook setup](https://github.com/joelmoss/niptuck#install).
