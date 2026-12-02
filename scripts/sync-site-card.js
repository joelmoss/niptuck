// The landing page's demo draws the extension's real card, so it uses the
// extension's own overlay stylesheet. This copies it into site/assets/card.css;
// test/site/card.test.js fails when the copy falls behind.
//   node scripts/sync-site-card.js
import { readFileSync, writeFileSync } from "node:fs";
import { resolve } from "node:path";

const root = resolve(import.meta.dirname, "..");
export const HEADER =
  "/* Copied from extension/content/overlay.js (STYLE) by scripts/sync-site-card.js: edit it there, then run the script. */\n";

export function overlayStyle(source = readFileSync(resolve(root, "extension/content/overlay.js"), "utf8")) {
  const start = source.indexOf("const STYLE = `");
  const end = source.indexOf("\n  `;", start);
  if (start < 0 || end < 0) throw new Error("no STYLE template in extension/content/overlay.js");
  const body = source.slice(start + "const STYLE = `".length, end);
  return body.replace(/^\n/, "").replace(/^ {4}/gm, "") + "\n";
}

// Run as a script, not imported by the test. import.meta.main holds for any path: spaces, symlinks.
if (import.meta.main) {
  writeFileSync(resolve(root, "site/assets/card.css"), HEADER + overlayStyle());
  console.log("wrote site/assets/card.css");
}
