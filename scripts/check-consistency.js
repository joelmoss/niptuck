// The `consistency` CI job: one X.Y.Z version across both plugins, the extension,
// the launchers and the website (docs/design.md, "Versions"), and matching copies of the
// licence and of the launcher in the OpenCode plugin.
import { readdirSync, readFileSync } from "node:fs";

const read = (path) => readFileSync(new URL(`../${path}`, import.meta.url), "utf8");
const problems = [];

const versions = {
  "plugins/niptuck/.codex-plugin/plugin.json": JSON.parse(read("plugins/niptuck/.codex-plugin/plugin.json")).version,
  "plugins/niptuck/.claude-plugin/plugin.json": JSON.parse(read("plugins/niptuck/.claude-plugin/plugin.json")).version,
  "extension/manifest.json": JSON.parse(read("extension/manifest.json")).version,
  "plugins/niptuck/bin/niptuck": read("plugins/niptuck/bin/niptuck").match(/^VERSION=(.*)$/m)?.[1],
  "plugins/niptuck/bin/niptuck.cmd": read("plugins/niptuck/bin/niptuck.cmd").match(/^set "VERSION=(.*)"\r?$/m)?.[1],
  "plugins/opencode/package.json": JSON.parse(read("plugins/opencode/package.json")).version,
  "plugins/opencode/bin/niptuck": read("plugins/opencode/bin/niptuck").match(/^VERSION=(.*)$/m)?.[1],
  "plugins/opencode/bin/niptuck.cmd": read("plugins/opencode/bin/niptuck.cmd").match(/^set "VERSION=(.*)"\r?$/m)?.[1],
};

for (const [file, v] of Object.entries(versions)) {
  if (!/^\d+\.\d+\.\d+$/.test(v ?? "")) problems.push(`${file}: version ${JSON.stringify(v)} isn't X.Y.Z`);
}
if (new Set(Object.values(versions)).size > 1) {
  problems.push(
    "versions differ:\n" + Object.entries(versions).map(([f, v]) => `  ${f}: ${v}`).join("\n"),
  );
}

// The website shows the version in data-version elements, which the release stamps.
const plugin = versions["plugins/niptuck/.claude-plugin/plugin.json"];
const site = readdirSync(new URL("../site", import.meta.url), { recursive: true }).filter((name) => name.endsWith(".html"));
const shown = site.flatMap((name) => [...read(`site/${name}`).matchAll(/data-version>([^<]*)</g)].map((m) => [name, m[1]]));
if (shown.length === 0) problems.push("site: no page shows the version (a data-version element)");
for (const [name, v] of shown) {
  if (v !== plugin) problems.push(`site/${name}: shows version ${JSON.stringify(v)}, want ${plugin}`);
}

const marketplace = JSON.parse(read(".claude-plugin/marketplace.json"));
if (marketplace.plugins.some((p) => "version" in p)) {
  problems.push(".claude-plugin/marketplace.json: set the version only in plugin.json");
}

for (const copy of ["plugins/niptuck/LICENSE", "plugins/opencode/LICENSE"]) {
  if (read("LICENSE") !== read(copy)) problems.push(`${copy} differs from LICENSE`);
}

// The OpenCode plugin may be installed on its own, so it carries a copy of
// the launcher and its checksums, which must be the Claude plugin's.
for (const file of ["bin/niptuck", "bin/niptuck.cmd", "bin/checksums.txt"]) {
  if (read(`plugins/opencode/${file}`) !== read(`plugins/niptuck/${file}`)) {
    problems.push(`plugins/opencode/${file} differs from plugins/niptuck/${file}`);
  }
}

// The shipped skill is design.md's agreed text, byte for byte: the
// four-backtick markdown block under "### The /niptuck skill".
const skill = read("docs/design.md").match(/^### The \/niptuck skill\n[\s\S]*?^````markdown\n([\s\S]*?)^````$/m)?.[1];
if (skill === undefined) {
  problems.push("docs/design.md: no ````markdown block under ### The /niptuck skill");
} else if (read("plugins/niptuck/skills/niptuck/SKILL.md") !== skill) {
  problems.push("plugins/niptuck/skills/niptuck/SKILL.md differs from the skill text in docs/design.md § The /niptuck skill");
}

if (problems.length) {
  console.error(problems.join("\n"));
  process.exit(1);
}
console.log(`consistent: ${Object.values(versions)[0]}`);
