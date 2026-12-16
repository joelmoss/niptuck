// scripts/release.js, the release workflow's steps: check the version, write
// checksums.txt, and stamp the version into the repo. Each test runs the
// script in a temporary copy of the files it touches.
import { test } from "node:test";
import assert from "node:assert/strict";
import { execFileSync, spawnSync } from "node:child_process";
import { cpSync, mkdtempSync, readdirSync, readFileSync, statSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";

const repo = fileURLToPath(new URL("../../", import.meta.url));
const script = join(repo, "scripts/release.js");
const stamped = [
  "plugins/niptuck/.claude-plugin/plugin.json",
  "extension/manifest.json",
  "plugins/niptuck/bin/niptuck",
  "plugins/niptuck/bin/niptuck.cmd",
  // The OpenCode plugin, with its own copy of the launcher (ADR 0004).
  "plugins/opencode/package.json",
  "plugins/opencode/bin/niptuck",
  "plugins/opencode/bin/niptuck.cmd",
];

function copyOfRepo() {
  const root = mkdtempSync(join(tmpdir(), "niptuck-release-"));
  for (const file of [
    ...stamped,
    ".claude-plugin/marketplace.json",
    "LICENSE",
    "plugins/niptuck/LICENSE",
    "plugins/opencode/LICENSE",
    "plugins/niptuck/bin/checksums.txt",
    "plugins/opencode/bin/checksums.txt",
    "scripts/check-consistency.js",
    "docs/design.md",
    "plugins/niptuck/skills/niptuck/SKILL.md",
  ]) {
    cpSync(join(repo, file), join(root, file));
  }
  // The website's pages, which show the version too.
  cpSync(join(repo, "site"), join(root, "site"), { recursive: true, filter: (src) => !src.includes("/fonts") });
  return root;
}

function release(root, ...args) {
  return spawnSync(process.execPath, [script, ...args], { cwd: root, encoding: "utf8" });
}

const current = JSON.parse(readFileSync(join(repo, "plugins/niptuck/.claude-plugin/plugin.json"), "utf8")).version;
const next = current.replace(/\d+$/, (z) => String(Number(z) + 1));

test("check accepts a version above the current one", () => {
  const res = release(copyOfRepo(), "check", next);
  assert.equal(res.status, 0, res.stderr);
});

test("check refuses anything that isn't a higher X.Y.Z", () => {
  const root = copyOfRepo();
  for (const bad of ["", "v1.2.3", "1.2", "1.2.3-beta", "01.2.3", current, "0.0.1"]) {
    const res = release(root, "check", bad);
    assert.equal(res.status, 1, `accepted ${JSON.stringify(bad)}`);
    assert.match(res.stderr, /version/);
  }
});

test("checksums writes the SHA-256 of each binary, in sha256sum's format", () => {
  const dist = mkdtempSync(join(tmpdir(), "niptuck-dist-"));
  writeFileSync(join(dist, "niptuck-linux-amd64"), "abc");
  writeFileSync(join(dist, "niptuck-darwin-arm64"), "");
  writeFileSync(join(dist, "niptuck-windows-amd64.exe"), "x");
  const root = copyOfRepo();
  const res = release(root, "checksums", dist);
  assert.equal(res.status, 0, res.stderr);
  // Known SHA-256 values of "", "abc" and "x".
  const want =
    "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855  niptuck-darwin-arm64\n" +
    "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad  niptuck-linux-amd64\n" +
    "2d711642b726b04401627ca9fbac32f5c8530fb1903cc4db02258717921a4881  niptuck-windows-amd64.exe\n";
  assert.equal(readFileSync(join(dist, "checksums.txt"), "utf8"), want);
  // Both plugins ship the same file beside their launcher.
  assert.equal(readFileSync(join(root, "plugins/niptuck/bin/checksums.txt"), "utf8"), want);
  assert.equal(readFileSync(join(root, "plugins/opencode/bin/checksums.txt"), "utf8"), want);
  // The launcher's own check agrees, where sha256sum or shasum is installed.
  const tool = ["sha256sum", "shasum"].find((t) => spawnSync("sh", ["-c", `command -v ${t}`]).status === 0);
  if (tool) {
    const args = tool === "shasum" ? ["-a", "256", "-c", "checksums.txt"] : ["-c", "checksums.txt"];
    execFileSync(tool, args, { cwd: dist });
  }
});

test("checksums refuses a folder with no binaries", () => {
  const res = release(copyOfRepo(), "checksums", mkdtempSync(join(tmpdir(), "niptuck-dist-")));
  assert.equal(res.status, 1);
  assert.match(res.stderr, /no niptuck-\* binaries/);
});

test("stamp writes the version everywhere it lives", () => {
  const root = copyOfRepo();
  const pages = readdirSync(join(root, "site"), { recursive: true })
    .filter((name) => name.endsWith(".html"))
    .map((name) => join("site", name));
  const before = Object.fromEntries([...stamped, ...pages].map((f) => [f, readFileSync(join(root, f), "utf8")]));

  const res = release(root, "stamp", "4.5.6");
  assert.equal(res.status, 0, res.stderr);

  assert.equal(JSON.parse(readFileSync(join(root, stamped[0]), "utf8")).version, "4.5.6");
  assert.equal(JSON.parse(readFileSync(join(root, stamped[1]), "utf8")).version, "4.5.6");
  assert.match(readFileSync(join(root, stamped[2]), "utf8"), /^VERSION=4\.5\.6$/m);
  assert.match(readFileSync(join(root, stamped[3]), "utf8"), /^set "VERSION=4\.5\.6"\r?$/m);
  assert.equal(JSON.parse(readFileSync(join(root, stamped[4]), "utf8")).version, "4.5.6");
  assert.match(readFileSync(join(root, stamped[5]), "utf8"), /^VERSION=4\.5\.6$/m);
  assert.match(readFileSync(join(root, stamped[6]), "utf8"), /^set "VERSION=4\.5\.6"\r?$/m);
  // Every version the website shows, the landing page's two included.
  const shown = pages.flatMap((f) => [...readFileSync(join(root, f), "utf8").matchAll(/data-version>([^<]*)</g)].map((m) => m[1]));
  assert.ok(shown.length >= 2, "the site shows the version");
  assert.deepEqual([...new Set(shown)], ["4.5.6"]);
  // Only the version changes: formatting, the manifest's manifest_version and the rest stay.
  for (const f of [...stamped, ...pages]) {
    const after = readFileSync(join(root, f), "utf8");
    assert.equal(after.replaceAll("4.5.6", current), before[f], `${f} changed beyond its version`);
  }
  assert.ok(statSync(join(root, stamped[2])).mode & 0o111, "launcher lost its exec bit");
  assert.ok(statSync(join(root, stamped[5])).mode & 0o111, "the OpenCode plugin's launcher lost its exec bit");
  // The consistency job agrees with the result.
  execFileSync(process.execPath, [join(root, "scripts/check-consistency.js")]);
});

test("stamp refuses a file whose version it can't find exactly once", () => {
  const root = copyOfRepo();
  const launcher = join(root, "plugins/niptuck/bin/niptuck");
  writeFileSync(launcher, readFileSync(launcher, "utf8").replace(/^VERSION=/m, "VERSION_="));
  const res = release(root, "stamp", "4.5.6");
  assert.equal(res.status, 1);
  assert.match(res.stderr, /plugins\/niptuck\/bin\/niptuck/);
  // Nothing was half-stamped.
  assert.equal(JSON.parse(readFileSync(join(root, stamped[0]), "utf8")).version, current);
});

test("stamp refuses an invalid version", () => {
  const res = release(copyOfRepo(), "stamp", "1.2");
  assert.equal(res.status, 1);
  assert.match(res.stderr, /version/);
});

test("stamp refuses a site that shows no version", () => {
  const root = copyOfRepo();
  for (const name of readdirSync(join(root, "site"), { recursive: true }).filter((n) => n.endsWith(".html"))) {
    const file = join(root, "site", name);
    writeFileSync(file, readFileSync(file, "utf8").replaceAll("data-version>", "data-v>"));
  }
  const res = release(root, "stamp", "4.5.6");
  assert.equal(res.status, 1);
  assert.match(res.stderr, /site: found no data-version/);
  assert.equal(JSON.parse(readFileSync(join(root, stamped[0]), "utf8")).version, current);
});

test("the consistency job refuses a site page showing another version", () => {
  const root = copyOfRepo();
  const page = join(root, "site/index.html");
  writeFileSync(page, readFileSync(page, "utf8").replace(/data-version>[^<]*</, "data-version>9.9.9<"));
  const res = spawnSync(process.execPath, [join(root, "scripts/check-consistency.js")], { encoding: "utf8" });
  assert.equal(res.status, 1);
  assert.match(res.stderr, /site\/index\.html: shows version "9\.9\.9"/);
});

test("the consistency job refuses an OpenCode launcher that differs from the Claude plugin's", () => {
  for (const file of ["bin/niptuck", "bin/niptuck.cmd", "bin/checksums.txt"]) {
    const root = copyOfRepo();
    const copy = join(root, "plugins/opencode", file);
    writeFileSync(copy, readFileSync(copy, "utf8") + "\n# changed\n");
    const res = spawnSync(process.execPath, [join(root, "scripts/check-consistency.js")], { encoding: "utf8" });
    assert.equal(res.status, 1, `${file}: ${res.stdout}`);
    assert.match(res.stderr, new RegExp(`plugins/opencode/${file.replace(".", "\\.")} differs from plugins/niptuck/${file.replace(".", "\\.")}`));
  }
});
