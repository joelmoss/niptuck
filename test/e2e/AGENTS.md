# Browser tests

Run `npm run e2e` from the repo root. It builds the binary and runs headless Chrome against
temporary fixture copies and isolated development bridges. For a fresh checkout:

- Install the pinned Chrome with `npx puppeteer browsers install chrome`.
- Run `npm ci --prefix fixtures/<name>` for each npm fixture with dependencies. CI discovers
  these by `package.json`. For Rails, use the fixture's Ruby version and install its bundle.
  Missing toolchains can skip a fixture locally but fail CI.

## Adding coverage

- Add cases to the fixture's `expected.json` ([golden data](../../docs/design.md#golden-data)).
  Register them with `goldenCases(env)` on the default Events route and `onWatchRoute()` for
  `niptuck watch`. Only these registrations count towards coverage, even across separate files.
  OpenCode and Claude Code can use Events. Monitor runs the watcher when Claude lacks Events.
- For a new fixture, follow [fixture apps](../../docs/design.md#fixture-apps). Bind to `127.0.0.1`
  on `{port}`. See `vite-vue.test.js` for both routes in one file and `static.test.js` with
  `static-watch.test.js` for split suites. Add a grouped Dependabot entry.
- Node runs files in parallel but suites within a file in series. Aim for about 15 seconds per
  file. Split long files by topic and share helpers in a file without the `.test.js` suffix.

## Driving a page

- Call `setup()` inside each `describe`. Give time-driven cases their own suite. See
  `harness/claude.js` for the stand-in's MCP calls and timing options, and `harness/index.js`
  for `setup`, `tracer` and `autoReload`. Auto-reload starts off.
- The overlay has a closed shadow root. Use `contentScript(page)` in `harness/browser.js`.
  See `harness/extension.js` for the test copy's permissions, reconnect timing and `e2eRetries()`.
