// `make demo`: try a development build end to end with a real agent, isolated from the live
// bridge (AGENTS.md, "Keep development isolated"). Starts a fixture app from a temporary copy
// under git, then runs the agent in that copy with this checkout's plugin, dist/niptuck, its own
// bridge port and a fresh state folder, with a first message that claims the app. When the agent
// exits, the bridge, the app and both temporary folders go.
//
//   node scripts/demo.js [claude|omp] [fixture] [-- agent args...]
import { execFileSync, spawn } from "node:child_process";
import { existsSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { LIVE_PORT, loadFixture, portFree, skipReason, startFixture } from "../test/e2e/harness/fixture.js";

const ROOT = resolve(import.meta.dirname, "..");
const PLUGIN = join(ROOT, "plugins/niptuck");
const BIN = join(ROOT, "dist/niptuck");

// Each agent loads this checkout's plugin its own way. omp gets the MCP server and skill from
// the installed niptuck@niptuck plugin, whose launcher runs NIPTUCK_BIN, and the omp extension
// from this checkout.
const AGENTS = {
  claude: { cmd: "claude", args: ["--plugin-dir", PLUGIN] },
  omp: { cmd: "omp", args: ["-e", join(PLUGIN, "omp.js")] },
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
if (port === LIVE_PORT) die(`NIPTUCK_PORT ${LIVE_PORT} is the live bridge's: pick another`);
if (!existsSync(BIN)) die("dist/niptuck is missing: run make build");

const fixture = loadFixture(fixtureName);
const skip = skipReason(fixture, { ci: false });
if (skip) die(skip.replace(/: skipped$/, ""));
if (fixture.start[0] === "node" && !existsSync(join(fixture.dir, "node_modules"))) {
  die(`fixtures/${fixtureName} has no node_modules: run npm ci --prefix fixtures/${fixtureName}`);
}
if (!(await portFree(port))) die(`port ${port} is in use: set NIPTUCK_PORT to a free one`);

const state = mkdtempSync(join(tmpdir(), "niptuck-demo-state-"));
const app = await startFixture(fixture);
// A repo in the copy, so `git diff` shows the agent's edits and Undo shows as a clean tree.
const git = (...args) => execFileSync("git", args, { cwd: app.folder, stdio: "ignore" });
git("init", "-q");
writeFileSync(join(app.folder, ".git/info/exclude"), "node_modules\nvendor\n.vite\n.svelte-kit\nniptuck-e2e-marker.txt\n");
git("add", "-A");
git("-c", "user.name=niptuck demo", "-c", "user.email=demo@niptuck.invalid", "commit", "-qm", "fixture");

// The agent's screen replaces anything printed here, so what the developer needs goes in its
// first message, which stays in the conversation.
const setup = `The app is at ${app.url()}. In Chrome, load the repo's extension/ and set Niptuck's port in its side panel to ${port}.`;
const prompt = `Claim ${app.url("/*")} with Niptuck and listen for tweaks. (${setup})`;
console.log(`\n  ${setup}\n  The app's copy: ${app.folder}\n`);

// The agent owns the terminal; ⌃C is its to handle, not this script's.
process.on("SIGINT", () => {});
const env = { ...process.env, NIPTUCK_BIN: BIN, NIPTUCK_PORT: String(port), NIPTUCK_STATE_DIR: state };
const child = spawn(agent.cmd, [...agent.args, ...extra, prompt], { cwd: app.folder, env, stdio: "inherit" });
const code = await new Promise((done) => {
  child.once("error", (error) => {
    console.error(`demo: couldn't start ${agent.cmd}: ${error.message}`);
    done(1);
  });
  child.once("exit", (status, signal) => done(status ?? (signal ? 1 : 0)));
});

// The bridge outlives the agent; stop it before its state folder goes.
try {
  const { port: bridgePort } = JSON.parse(readFileSync(join(state, "bridge.json"), "utf8"));
  await fetch(`http://127.0.0.1:${bridgePort}/shutdown`, { method: "POST", headers: { "x-niptuck": "1" }, signal: AbortSignal.timeout(5000) });
} catch {} // no bridge started, or it already stopped
await app.stop();
rmSync(state, { recursive: true, force: true });
process.exit(code);
