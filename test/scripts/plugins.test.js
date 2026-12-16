// The CLI tests exercise the hook handlers. Check that the installed plugins
// actually send those handlers the calls that link sessions and record Undo.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync, realpathSync, statSync } from "node:fs";
import { resolve, sep } from "node:path";

const root = resolve(import.meta.dirname, "../..");
const json = (path) => JSON.parse(readFileSync(path, "utf8"));

function pluginFile(dir, file) {
  const path = realpathSync(resolve(dir, file));
  assert.ok(path.startsWith(dir + sep) && statSync(path).isFile(), `${file} must be a file inside ${dir}`);
  return path;
}

function checkHooks({ hooks }, launcher, claim, edits) {
  function commands(event, name) {
    return hooks[event]
      .filter(({ matcher }) => !matcher || new RegExp(matcher).test(name))
      .flatMap((group) => group.hooks.filter((h) => h.type === "command").map((h) => h.command));
  }
  assert.deepEqual(commands("PostToolUse", claim), [`${launcher} hook claimed`], claim);
  assert.deepEqual(commands("PostToolUse", `${claim}s`), [], "listing claims must not link a session");
  for (const edit of edits) {
    assert.deepEqual(commands("PreToolUse", edit), [`${launcher} hook pre-edit`], edit);
  }
  assert.deepEqual(commands("SessionEnd", "exit"), [`${launcher} hook session-end`]);
}

test("Claude Code links the plugin's claim and captures file and notebook edits", () => {
  const market = json(resolve(root, ".claude-plugin/marketplace.json"));
  const dir = realpathSync(resolve(root, market.plugins.find((p) => p.name === "niptuck").source));
  const plugin = json(pluginFile(dir, ".claude-plugin/plugin.json"));
  assert.equal(plugin.name, "niptuck");
  pluginFile(dir, "skills/niptuck/SKILL.md");
  const server = json(pluginFile(dir, ".mcp.json")).mcpServers.niptuck;
  pluginFile(dir, "bin/niptuck");
  assert.equal(server.command, "${CLAUDE_PLUGIN_ROOT}/bin/niptuck");
  assert.deepEqual(server.args, ["mcp"]);
  const claim = `mcp__plugin_${plugin.name}_niptuck__claim`;
  checkHooks(json(pluginFile(dir, "hooks/hooks.json")), `"${server.command}"`, claim, ["Edit", "Write", "NotebookEdit"]);
});

test("Codex loads the skill, enables wait, forwards the isolated bridge and captures patches", () => {
  const market = json(resolve(root, ".agents/plugins/marketplace.json"));
  const entry = market.plugins.find((p) => p.name === "niptuck");
  const dir = realpathSync(resolve(root, entry.source.path));
  const plugin = json(pluginFile(dir, ".codex-plugin/plugin.json"));
  assert.equal(`${plugin.name}@${market.name}`, "niptuck@niptuck");
  pluginFile(dir, resolve(dir, plugin.skills, "niptuck/SKILL.md"));
  const server = json(pluginFile(dir, plugin.mcpServers)).mcpServers.niptuck;
  assert.equal(pluginFile(dir, resolve(dir, server.cwd, server.command)), pluginFile(dir, "bin/niptuck"));
  assert.deepEqual(server.args, ["mcp"]);
  assert.equal(server.env.NIPTUCK_AGENT, "codex");
  for (const key of ["NIPTUCK_BIN", "NIPTUCK_PORT", "NIPTUCK_STATE_DIR"]) {
    assert.ok(server.env_vars.includes(key), `missing ${key}`);
  }
  checkHooks(json(pluginFile(dir, plugin.hooks)), 'NIPTUCK_AGENT=codex "${PLUGIN_ROOT}/bin/niptuck"', "mcp__niptuck__claim", ["apply_patch"]);
});
