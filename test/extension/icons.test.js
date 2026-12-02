// The toolbar icon sets the worker swaps between (lib/icons.js): each file is
// in the extension at the size it's listed for, and the light set is the
// manifest's default.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { TOOLBAR_ICONS } from "../../extension/lib/icons.js";

const extension = resolve(import.meta.dirname, "../../extension");
// A PNG's width and height sit at bytes 16 and 20 of its IHDR chunk.
const size = (file) => {
  const png = readFileSync(resolve(extension, file));
  return [png.readUInt32BE(16), png.readUInt32BE(20)];
};

test("the light set is the manifest's default toolbar icon", () => {
  const manifest = JSON.parse(readFileSync(resolve(extension, "manifest.json"), "utf8"));
  assert.deepEqual(manifest.action.default_icon, { ...TOOLBAR_ICONS.light });
});

for (const [scheme, icons] of Object.entries(TOOLBAR_ICONS)) {
  test(`every ${scheme} toolbar icon is a PNG of its size`, () => {
    assert.deepEqual(Object.keys(icons), ["16", "32"]);
    for (const [px, file] of Object.entries(icons)) assert.deepEqual(size(file), [Number(px), Number(px)], file);
  });
}
