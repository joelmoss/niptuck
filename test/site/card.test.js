// The demo's card is the extension's card: its stylesheet is a copy of the
// overlay's, kept by scripts/sync-site-card.js.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { HEADER, overlayStyle } from "../../scripts/sync-site-card.js";

test("site/assets/card.css is the extension's overlay stylesheet", () => {
  const copy = readFileSync(resolve(import.meta.dirname, "../../site/assets/card.css"), "utf8");
  assert.ok(copy === HEADER + overlayStyle(), "site/assets/card.css is out of date: run node scripts/sync-site-card.js");
});
