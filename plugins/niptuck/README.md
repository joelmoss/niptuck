# Niptuck

Point at any element of your running web app in Chrome, describe a tweak, and the Claude Code
session that claimed the page makes the change. You follow it in a card pinned to the element,
and you can undo it. It works with any web app, without changes to the app.

This plugin provides Niptuck's MCP server (`niptuck mcp`), the `/niptuck` skill, the launcher that
fetches the `niptuck` binary, and the hooks that link a session to its claim and record changes for
Undo. The Chrome extension comes with the `niptuck` binary. Using OpenCode instead? See
`plugins/opencode`. See https://github.com/joelmoss/niptuck.

Install it with `/plugin marketplace add joelmoss/niptuck`, then `/plugin install niptuck@niptuck`.
