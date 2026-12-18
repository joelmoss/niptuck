// `make demo`: try a development build end to end with a real agent, isolated from the live
// bridge (AGENTS.md, "Keep development isolated"). Starts a fixture app from a temporary copy
// under git, then runs the agent in that copy with this checkout's plugin, its own copy of
// dist/niptuck, its own bridge port and a fresh state folder, with a first message that claims
// the app. When the agent exits, every process running that copy (bridge, MCP server, watchers),
// the app and both temporary folders go.
//
//   node scripts/demo.js [claude|omp] [fixture] [-- agent args...]
import { execFileSync, spawn } from "node:child_process";
import { copyFileSync, existsSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { LIVE_PORT, loadFixture, portFree, skipReason, startFixture } from "../test/e2e/harness/fixture.js";
import { alive, sleep } from "../test/e2e/harness/util.js";

const ROOT = resolve(import.meta.dirname, "..");
const PLUGIN = join(ROOT, "plugins/niptuck");
const BUILD = join(ROOT, "dist/niptuck");

// Each agent loads this checkout's plugin its own way. omp gets the MCP server and skill from
// the installed niptuck@niptuck plugin, whose launcher runs NIPTUCK_BIN, and the omp extension
// from this checkout only: --no-extensions keeps an installed release's copy from loading too.
const AGENTS = {
  claude: { cmd: "claude", args: ["--plugin-dir", PLUGIN] },
  omp: { cmd: "omp", args: ["--no-extensions", "-e", join(PLUGIN, "omp.js")] },
};

const split = process.argv.indexOf("--");
const [agentName = "claude", fixtureName = "vite-react19"] = process.argv.slice(2, split < 0 ? undefined : split);
const extra = split < 0 ? [] : process.argv.slice(split + 1);
const agent = AGENTS[agentName];
const port = Number(process.env.NIPTUCK_PORT || 47402);

const die = (message) => {
  console.error(`demo: ${message}`);
  process.exit(1);
};
if (!agent) die(`unknown agent "${agentName}": use ${Object.keys(AGENTS).join(" or ")}`);
if (!existsSync(join(ROOT, "fixtures", fixtureName, "fixture.json"))) die(`no fixture "${fixtureName}" in fixtures/`);
if (!Number.isInteger(port) || port < 1 || port > 65535) die(`NIPTUCK_PORT ${process.env.NIPTUCK_PORT} isn't a port`);
if (port === LIVE_PORT) die(`NIPTUCK_PORT ${LIVE_PORT} is the live bridge's: pick another`);
if (!existsSync(BUILD)) die("dist/niptuck is missing: run make build");

const fixture = loadFixture(fixtureName);
const skip = skipReason(fixture, { ci: false });
if (skip) die(skip.replace(/: skipped$/, ""));
if (needsInstall(fixture.dir) && !existsSync(join(fixture.dir, "node_modules"))) {
  die(`fixtures/${fixtureName} has no node_modules: run npm ci --prefix fixtures/${fixtureName}`);
}
if (!(await portFree(port))) die(`port ${port} is in use: set NIPTUCK_PORT to a free one`);

// The agent owns the terminal: ⌃C is its to handle. A hangup or kill reaches it too, and this
// script cleans up once it has exited.
process.on("SIGINT", () => {});
let child;
for (const signal of ["SIGHUP", "SIGTERM"]) process.on(signal, () => child?.kill(signal));

const state = mkdtempSync(join(tmpdir(), "niptuck-demo-state-"));
// This run's own binary: every process it starts runs this path, so cleanup finds exactly them.
const bin = join(state, "niptuck");
copyFileSync(BUILD, bin);
let app;
let code = 1;
try {
  app = await startFixture(fixture);
  // A repo in the copy, so `git diff` shows the agent's edits and Undo shows as a clean tree.
  // The developer's own signing and hooks have no place in it.
  const git = (...args) => execFileSync("git", args, { cwd: app.folder, stdio: "ignore" });
  git("init", "-q");
  writeFileSync(join(app.folder, ".git/info/exclude"), "node_modules\nvendor\n.vite\n.svelte-kit\nniptuck-e2e-marker.txt\n");
  git("add", "-A");
  git("-c", "user.name=niptuck demo", "-c", "user.email=demo@niptuck.invalid", "commit", "-q", "--no-verify", "--no-gpg-sign", "-m", "fixture");

  // The agent's screen replaces anything printed here, so what the developer needs goes in its
  // first message, which stays in the conversation.
  const setup = `The app is at ${app.url()}. In Chrome, load the repo's extension/ and set Niptuck's port in its side panel to ${port}.`;
  const prompt = `Claim ${app.url("/*")} with Niptuck and listen for tweaks. (${setup})`;
  console.log(`\n  ${setup}\n  The app's copy: ${app.folder}\n`);

  const env = { ...process.env, NIPTUCK_BIN: bin, NIPTUCK_PORT: String(port), NIPTUCK_STATE_DIR: state };
  child = spawn(agent.cmd, [...agent.args, ...extra, prompt], { cwd: app.folder, env, stdio: "inherit" });
  code = await new Promise((done) => {
    child.once("error", (error) => {
      console.error(`demo: couldn't start ${agent.cmd}: ${error.message}`);
      done(1);
    });
    child.once("exit", (status, signal) => done(status ?? (signal ? 1 : 0)));
  });
} finally {
  await stopProcesses(bin);
  await app?.stop();
  rmSync(state, { recursive: true, force: true });
}
process.exit(code);

// Whether a fixture has packages to install: static has none, so no node_modules.
function needsInstall(dir) {
  const file = join(dir, "package.json");
  if (!existsSync(file)) return false;
  const { dependencies = {}, devDependencies = {} } = JSON.parse(readFileSync(file, "utf8"));
  return Object.keys(dependencies).length + Object.keys(devDependencies).length > 0;
}

// Stops every process running this run's binary. Watchers and MCP servers go first: a watcher
// would start a new bridge within about 10 seconds of this one stopping, and an agent's worker
// can outlive the agent. Whatever is left after the grace period is killed.
async function stopProcesses(path, grace = 5000) {
  const running = () =>
    execFileSync("ps", ["-axo", "pid=,command="], { encoding: "utf8" })
      .split("\n")
      .map((line) => line.trim().match(/^(\d+) (.*)$/))
      .filter((m) => m && (m[2] === path || m[2].startsWith(`${path} `)))
      .map((m) => ({ pid: Number(m[1]), bridge: m[2] === `${path} bridge` }));
  const signal = (procs, sig) =>
    procs.forEach(({ pid }) => {
      try {
        process.kill(pid, sig);
      } catch {} // it exited since the listing
    });
  const end = Date.now() + grace;
  const until = async (procs) => {
    while (procs.some(({ pid }) => alive(pid)) && Date.now() < end) await sleep(50);
  };
  const others = running().filter((p) => !p.bridge);
  signal(others, "SIGTERM");
  await until(others);
  // The bridge shuts down cleanly on SIGTERM, as on POST /shutdown.
  const all = running();
  signal(all, "SIGTERM");
  await until(all);
  signal(running(), "SIGKILL");
}
