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

function checkHooks({ hooks }, { launcher, claim, edits, unrelated, endReasons }) {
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
  for (const tool of unrelated) {
    assert.deepEqual(commands("PreToolUse", tool), [], `${tool} must not trigger edit capture`);
  }
  for (const reason of endReasons) {
    assert.deepEqual(commands("SessionEnd", reason), [`${launcher} hook session-end`], reason);
  }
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
  checkHooks(json(pluginFile(dir, "hooks/hooks.json")), {
    launcher: `"${server.command}"`,
    claim: `mcp__plugin_${plugin.name}_niptuck__claim`,
    edits: ["Edit", "Write", "NotebookEdit"],
    unrelated: ["Read", "Bash", "Grep"],
    endReasons: ["exit", "clear"],
  });
});

test("Codex loads the skill, enables wait, forwards the isolated bridge and captures patches", () => {
  const market = json(resolve(root, ".agents/plugins/marketplace.json"));
  const entry = market.plugins.find((p) => p.name === "niptuck");
  const dir = realpathSync(resolve(root, entry.source.path));
  const plugin = json(pluginFile(dir, ".codex-plugin/plugin.json"));
  assert.equal(`${plugin.name}@${market.name}`, "niptuck@niptuck");
  assert.equal(pluginFile(dir, resolve(dir, plugin.skills, "niptuck/SKILL.md")), pluginFile(dir, "codex/skills/niptuck/SKILL.md"));
  const server = json(pluginFile(dir, plugin.mcpServers)).mcpServers.niptuck;
  const cwd = realpathSync(resolve(dir, server.cwd));
  assert.ok((cwd === dir || cwd.startsWith(dir + sep)) && statSync(cwd).isDirectory(), `invalid Codex working directory: ${cwd}`);
  assert.equal(pluginFile(dir, resolve(cwd, server.command)), pluginFile(dir, "bin/niptuck"));
  assert.deepEqual(server.args, ["mcp"]);
  assert.equal(server.env.NIPTUCK_AGENT, "codex");
  for (const key of ["NIPTUCK_BIN", "NIPTUCK_PORT", "NIPTUCK_STATE_DIR"]) {
    assert.ok(server.env_vars.includes(key), `missing ${key}`);
  }
  checkHooks(json(pluginFile(dir, plugin.hooks)), {
    launcher: 'NIPTUCK_AGENT=codex "${PLUGIN_ROOT}/bin/niptuck"',
    claim: "mcp__niptuck__claim",
    edits: ["apply_patch"],
    unrelated: ["shell_command", "exec_command", "mcp__niptuck__work"],
    endReasons: ["exit"],
  });
});
