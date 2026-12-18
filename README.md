<h1>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/logo/niptuck-logo-dark.svg" />
    <img src="docs/logo/niptuck-logo.svg" alt="Niptuck" width="296" height="80" />
  </picture>
</h1>

Point at any element of your running web app in Chrome, describe a **tweak**, and the agent
session that claimed the page makes the change: Claude Code, OpenCode or Codex CLI. You follow
it in a card pinned to the element, and you can undo it. It works with any web app, without changes
to the app.

```
Chrome extension  ──HTTP (127.0.0.1)──>  niptuck bridge (Go, SQLite)  <──HTTP──  niptuck mcp, hooks  <──MCP──  agent session
  overlay, pins,                           tweaks, claims, changes,             (and niptuck watch)            Claude Code, OpenCode
  card, side panel                         inbox, screenshots                                                  or Codex CLI (experimental)
```

> **Status**: released. v1.0.0 is the first public release ([releases](https://github.com/joelmoss/niptuck/releases)),
> and the docs, with a live demo, are at [developwithstyle.com/niptuck](https://developwithstyle.com/niptuck/).
> To run a change of your own, see [Trying your changes in your own apps](#trying-your-changes-in-your-own-apps).

## Install

1. Install the plugin for your agent.

   **Claude Code**: add the marketplace and install the plugin:

   ```
   /plugin marketplace add joelmoss/niptuck
   /plugin install niptuck@niptuck
   ```

   **OpenCode**: add the plugin to your global `opencode.json`. It follows the releases within the
   major version, so it updates itself:

   ```jsonc
   {
     "$schema": "https://opencode.ai/config.json",
     "plugins": ["github:joelmoss/niptuck#semver:^2::path:plugins/opencode"]
   }
   ```

   **Codex CLI** (experimental): install from the Niptuck repository:

   ```sh
   codex plugin marketplace add joelmoss/niptuck
   codex plugin add niptuck@niptuck
   ```

   Start a new session in your app. Review and trust Niptuck's three hooks in `/hooks` so Codex
   can record edits for Undo and release claims on exit. Use `$niptuck:niptuck` in place of
   `/niptuck` below. See [Testing the Codex plugin locally](#testing-the-codex-plugin-locally)
   to run a development build.

   **omp**: install the Claude Code plugin from the same marketplace:

   ```sh
   omp plugin marketplace add joelmoss/niptuck
   omp plugin install niptuck@niptuck
   ```

   Start a new omp session in your app. The plugin's omp extension records edits for Undo,
   including a task subagent's, and releases claims when the session ends, on `/clear` and on
   `/new`.

   Each plugin's launcher downloads the `niptuck` binary for your platform on first run (macOS
   arm64 and Intel, Linux x64 and arm64; Windows x64 is untested) and checks its SHA-256.

2. Run `/niptuck <url>` once (below). The first run starts the bridge, which writes the Chrome
   extension to `~/.local/state/niptuck/extension/`.

3. Load the extension in Chrome: open `chrome://extensions`, turn on **Developer mode**, click
   **Load unpacked** and choose `~/.local/state/niptuck/extension` (on macOS the file picker
   hides `~/.local`: press ⌘⇧G and paste the path). It keeps itself at the bridge's version from then
   on. Working on Niptuck itself? Load the repo's `extension/` folder instead (see
   [Trying your changes in your own apps](#trying-your-changes-in-your-own-apps)).

4. Open the Niptuck side panel and click **Allow access**, once. Without site access ⌥-click
   does nothing.

In Claude Code, the claim checks `"mcp__plugin_niptuck_niptuck"` and, when using Monitor,
`"Bash(niptuck watch *)"`. Allowing them stops later turns from waiting on a permission prompt
(an existing `"Bash(niptuck *)"` already covers the second). In OpenCode, the
plugin lets Niptuck's own tools run without asking, unless a rule of yours denies them.

## Use

In the Claude Code or OpenCode session working on your app:

| Command | Does |
|---|---|
| `/niptuck http://localhost:3000/*` | claims the pages matching the pattern and starts listening via MCP Events or Claude Code's Monitor |
| `/niptuck` | lists each claim's pattern, project folder and agent |
| `/niptuck release [pattern]` | releases one claim, or all of this session's |

To try [Claude Code's MCP Events beta](https://code.claude.com/docs/en/mcp#mcp-events), start
an eligible interactive terminal session with
`CLAUDE_CODE_EXPERIMENTAL_MCP_EVENTS=1 CLAUDE_CODE_EXPERIMENTAL_CODE_MODE=0 claude`.
`/niptuck` checks for events before claiming. Approve the `tweaks` subscription when prompted.
Check `/tasks` to see it. When Events are unavailable, Niptuck uses Monitor instead.

In **Codex CLI**, use `$niptuck:niptuck http://localhost:3000/*` to claim and listen. Send
tweaks while the turn is active. Codex renews the wait automatically, even when no tweaks arrive.
Press Esc to interrupt listening, then use `$niptuck:niptuck listen` to resume or
`$niptuck:niptuck release` to release. A tweak can't wake an idle Codex conversation.

In **omp**, which runs a plugin's skills as `/skill:<name>`, write `/skill:niptuck` in place of
`/niptuck`. omp listens with `niptuck watch` as a background job, which wakes an idle session.

Then, on a claimed page in Chrome:

- **⌥-click** an element (or toggle pick mode with the toolbar button or **⌥⇧C**) and write what
  you want changed.
- **⇧-click** adds more elements to the same tweak; select text first to tweak exactly that text;
  **⌥-drag** a box over any area, empty space included.
- Follow the card from **Waiting for a session** to **Change saved**. The agent can also ask a
  question or decline with a reason. **Undo** on the card reverses the change.
- **⌥⇧N** opens the side panel, **⌥⇧H** hides or shows the site's pins.

The agent gets a brief for each tweak: your request, the elements, their styles and markup, a
screenshot, and where their source lives. It finds the source from React, Vue 3 and Svelte
development builds, Rails template annotations, Proscenium CSS module names and the page's
stylesheets. Changes are never committed for you.

The card names the session's agent ("Claude Code is working on it", "OpenCode has it"). Under the
hood every agent drives Niptuck through one MCP server, `niptuck mcp`, whose tools and instructions
are the same everywhere ([ADR 0004](docs/adr/0004-agents-use-niptuck-through-mcp.md)).

## Uninstall

In Claude Code, `/plugin uninstall niptuck@niptuck` (and `/plugin marketplace remove niptuck`); in
OpenCode, remove the plugin entry from `opencode.json`. In Codex, run
`codex plugin remove niptuck@niptuck`. In omp, run `omp plugin uninstall niptuck@niptuck`. Then remove the extension in
`chrome://extensions`, and delete `~/.local/state/niptuck/`.

## Working on Niptuck

You need Go 1.27, Node 26 (`.nvmrc`) and Chrome for Testing
(`npx puppeteer browsers install chrome`). Before running the browser tests,
[install the fixture dependencies](test/e2e/AGENTS.md).

```sh
go test -race ./... && go vet ./... && gofmt -l .
npm ci && npm test
npm run e2e                     # headless Chrome against the apps in fixtures/
npm run check:consistency
```

### Trying your changes in your own apps

`make install` makes your local build *your* Niptuck: it runs on the usual port and state folder, in
every Claude Code session, with no environment variables and no new session. Set it up once:

1. In any Claude Code session: `/plugin marketplace add /absolute/path/to/niptuck`, then
   `/plugin install niptuck@niptuck`, then `/reload-plugins`. A marketplace added from a local path
   loads the plugin in place, so edits to the skill, hooks, MCP config and launcher take effect at the next
   `/reload-plugins`, whatever the version says.
2. `make install`: builds the binary, stamped with the plugin's version, into the folder the
   launcher looks in before downloading.
3. In Chrome, load the repo's `extension/` folder unpacked (Developer mode on), then click **Allow
   access** in its side panel. Its port is already the default. Load the repo's folder, not
   `~/.local/state/niptuck/extension`: the bridge rewrites that copy only when its version changes,
   and `make install` keeps the plugin's version, so the copy there falls behind your edits. If
   Chrome already has the state folder's copy, remove it first.

Then `/niptuck <url>` in any session, on any app. After a change:

- **Go**: `make install` again. It stops the running bridge; a watcher starts the new one within
  about 10 seconds, and claims carry over.
- **Extension**: click reload on Niptuck in `chrome://extensions`.
- **Skill, hooks or MCP config**: `/reload-plugins` in the sessions using them. The MCP server's
  tools and instructions are in the binary: they change with `make install`, once the agent restarts the server (`/reload-plugins`).

This is the live Niptuck, not an isolated one. The launcher runs whatever is in
`~/.local/state/niptuck/bin/<version>/` for its version and downloads nothing while it's
there, so your build stays until you delete that folder; then the launcher downloads the release.
To switch to the published plugin, `/plugin marketplace remove niptuck`, then follow
[Install](#install).

### An isolated development bridge

The e2e suite, and anything that must not touch your live Niptuck, runs a development build
(`make build`, which writes `dist/niptuck`) through `NIPTUCK_BIN`. It must have its own port and state
folder, so it never reaches the live bridge:

```sh
NIPTUCK_BIN="$PWD/dist/niptuck" NIPTUCK_PORT=47400 NIPTUCK_STATE_DIR=/tmp/niptuck-state claude --plugin-dir plugins/niptuck
```

Set **Niptuck's port** in the extension's side panel to the `NIPTUCK_PORT` you chose.

### Trying a change with a real agent

`make demo` builds `dist/niptuck`, starts a fixture app from a temporary copy and opens an agent in
that copy on an isolated development bridge (port 47402 unless you set `NIPTUCK_PORT`):

```sh
make demo                                  # Claude Code with this checkout's plugin, on vite-react19
make demo AGENT=omp FIXTURE=vite-vue       # any folder in fixtures/
make demo AGENT=omp ARGS="--model sonnet"  # extra arguments for the agent
```

The agent's first message claims the app and gives its URL. Load the repo's `extension/` in Chrome
and set **Niptuck's port** in its side panel to 47402, once. The copy is a git repository, so `git diff`
shows the agent's edits and an Undo leaves it clean. When the agent exits, every Niptuck process
the run started (bridge, MCP server, watchers), the app and the copy go.

For omp, install the plugin first (see [Install](#install)): it supplies the MCP server and skill,
running your build through `NIPTUCK_BIN`, and `make demo` loads the omp extension from this
checkout.

### Testing the Codex plugin locally

From the repository root, with the port free:

```sh
make build
codex plugin marketplace add "$PWD"
codex plugin add niptuck@niptuck
export NIPTUCK_BIN="$PWD/dist/niptuck"
export NIPTUCK_PORT=47401
export NIPTUCK_STATE_DIR="$(mktemp -d)"
codex --no-daemon
```

`--no-daemon` makes Codex inherit the three exports from this terminal. A shared server started
earlier can pick up the released binary instead and fail with `unknown command "mcp"`.

In `/hooks`, review the claim, patch and session-end hooks. In `/mcp`, check that `niptuck`
includes `wait` before claiming. If it's missing, check the exports and restart Codex from
the same terminal with `--no-daemon`.

On first use, the skill offers to preapprove Niptuck's MCP tools across projects in
`~/.codex/config.toml` (or `$CODEX_HOME/config.toml`). It asks before editing and respects
existing approval rules. Approving `claim` and `claims` individually doesn't approve `wait`.
If a page is claimed but Codex never picks up a tweak, check for a pending `niptuck.wait` approval.
Restart Codex if the current session still asks for approval after saving the server default.

To preapprove just the Niptuck plugin's MCP tools for one run, start Codex with:

```sh
codex --no-daemon -c 'plugins.niptuck@niptuck.mcp_servers.niptuck.default_tools_approval_mode="approve"'
```

Load the repo's `extension/` in a separate Chrome profile, allow site access
and set **Niptuck's port** to `47401`. Start `node server.mjs 5173` in `fixtures/static/`
in another terminal, then use `$niptuck:niptuck http://localhost:5173` in Codex. Send a tweak
from Chrome, check Undo, then run `$niptuck:niptuck release`.

`AGENTS.md` has the full working notes; the agreed design is in [`docs/design.md`](docs/design.md),
the vocabulary in [`GLOSSARY.md`](GLOSSARY.md), and decisions in [`docs/adr/`](docs/adr/).

## Licence

[MIT](LICENSE)
