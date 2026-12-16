// Test files run in separate processes. Only the full suite collects round trips:
// running a single file directly needn't cover the other fixtures or routes.
import { mkdtempSync, readdirSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { FIXTURES, loadFixture, skipReason } from "./fixture.js";
import { ROUTES } from "./claude.js";

export function globalSetup() {
  process.env.NIPTUCK_E2E_COVERAGE = mkdtempSync(join(tmpdir(), "niptuck-round-trips-"));
}

export function completed(fixture, c, route) {
  const dir = process.env.NIPTUCK_E2E_COVERAGE;
  if (dir) writeFileSync(join(dir, `${fixture.name}-${route}-${fixture.cases.indexOf(c)}`), "");
}

export function globalTeardown() {
  const dir = process.env.NIPTUCK_E2E_COVERAGE;
  const seen = new Set(readdirSync(dir));
  rmSync(dir, { recursive: true });
  const missing = [];
  for (const entry of readdirSync(FIXTURES, { withFileTypes: true })) {
    if (!entry.isDirectory()) continue;
    const fixture = loadFixture(entry.name);
    if (skipReason(fixture)) continue;
    for (const [i, c] of fixture.cases.entries()) {
      for (const route of ROUTES) {
        if (!seen.has(`${fixture.name}-${route}-${i}`)) missing.push(`${fixture.name} (${route}): ${c.name}`);
      }
    }
  }
  if (missing.length) {
    console.error(`Missing golden round trips:\n${missing.join("\n")}`);
    process.exitCode = 1;
  }
}
