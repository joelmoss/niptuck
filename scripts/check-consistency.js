// The `consistency` CI job: one X.Y.Z version across the plugin, the extension,
// the launcher and the website (docs/design.md, "Versions"), and matching licence copies.
import { readdirSync, readFileSync } from "node:fs";

const read = (path) => readFileSync(new URL(`../${path}`, import.meta.url), "utf8");
const problems = [];

const versions = {
  "plugins/niptuck/.claude-plugin/plugin.json": JSON.parse(read("plugins/niptuck/.claude-plugin/plugin.json")).version,
  "extension/manifest.json": JSON.parse(read("extension/manifest.json")).version,
  "plugins/niptuck/bin/niptuck": read("plugins/niptuck/bin/niptuck").match(/^VERSION=(.*)$/m)?.[1],
  "plugins/niptuck/bin/niptuck.cmd": read("plugins/niptuck/bin/niptuck.cmd").match(/^set "VERSION=(.*)"\r?$/m)?.[1],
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

if (read("LICENSE") !== read("plugins/niptuck/LICENSE")) {
  problems.push("plugins/niptuck/LICENSE differs from LICENSE");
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
