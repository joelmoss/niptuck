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

- **A URL or pattern**: call `claim` with it, passing `session` if an earlier claim in this
  conversation returned a token. Relay each warning in one line, then start listening exactly as
  its result says: subscribe to the `tweaks` event or start a Monitor running
  `niptuck watch --session <token>`. Use only the route the claim selected.
- **Nothing**: call `claims`, show the result in a short list, and stop. Claim nothing.
- **`release`, optionally with a pattern**: call `release` with this conversation's token (and
  the pattern), say what was released, and stop.
