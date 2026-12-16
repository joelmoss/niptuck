---
name: niptuck
description: Claim pages of your running app for this session, so tweaks sent from the Niptuck Chrome extension arrive here and get made.
disable-model-invocation: true
argument-hint: "[<url> | release [<pattern>]]"
allowed-tools: mcp__plugin_niptuck_niptuck, Bash(niptuck watch *)
---

# /niptuck

The developer points at part of their running app in Chrome, writes a **tweak**, and it arrives
here. Niptuck's MCP server (tools `mcp__plugin_niptuck_niptuck__*`) carries the instructions for
handling tweaks: follow them.

## Arguments: $ARGUMENTS

- **A URL or pattern**: first look up `McpEvents` with ToolSearch. If available, call `McpEvents`
  with no arguments to list events before claiming. If unavailable, continue with the claim.
  Call `claim` with the URL or pattern and this conversation's `session` token if it has one.
  Relay each warning in one line. Follow the claim's instructions: use `McpEvents` to subscribe
  to `tweaks` or start a Monitor running `niptuck watch --session <token>`. Never start both.
- **Nothing**: call `claims`, show the result in a short list, and stop. Claim nothing.
- **`release`, optionally with a pattern**: call `release` with this conversation's token (and
  the pattern), say what was released, and stop.
