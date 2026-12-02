// The docs pages are plain HTML, each with its own copy of the drawing index
// and the pager. Every page's index must list every docs page, in one order,
// and its pager must step through them in that order.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { dirname, join, relative, resolve } from "node:path";

const site = resolve(import.meta.dirname, "../../site");
const docs = join(site, "docs");
const pages = readdirSync(docs, { recursive: true })
  .filter((name) => name.endsWith("index.html"))
  .map((name) => join(docs, name));

// A link as the page it reaches, relative to site/: "docs/using/".
const reach = (from, href) => relative(site, resolve(dirname(from), href)).replace(/\/?$/, "/").replace(/^\/$/, "");

function indexOf(file) {
  const html = readFileSync(file, "utf8");
  const list = html.match(/<ol class="index-list"[^>]*>([\s\S]*?)<\/ol>\s*<\/div>\s*<\/nav>/)?.[1] ?? "";
  return [...list.matchAll(/<a href="([^"]+)"[^>]*><span class="sheet-no">([^<]+)<\/span><span>([^<]+)<\/span><\/a>/g)].map(
    ([, href, no, title]) => ({ page: reach(file, href), no, title }),
  );
}

function pagerOf(file) {
  const nav = readFileSync(file, "utf8").match(/<nav class="pager"[^>]*>([\s\S]*?)<\/nav>/)?.[1] ?? "";
  return Object.fromEntries(
    [...nav.matchAll(/<a href="([^"]+)"><small>(Previous|Next) · /g)].map(([, href, way]) => [way, reach(file, href)]),
  );
}

test("every docs page's index lists every docs page, the same way", () => {
  const first = indexOf(pages[0]);
  assert.deepEqual(
    first.map((e) => e.page).sort(),
    pages.map((p) => reach(p, ".")).sort(),
    "the index lists exactly the docs pages",
  );
  for (const file of pages) assert.deepEqual(indexOf(file), first, `${relative(site, file)}'s index differs`);
});

test("the pager steps through the docs in the index's order", () => {
  const order = indexOf(pages[0]).map((e) => e.page);
  for (const file of pages) {
    const at = order.indexOf(reach(file, "."));
    assert.deepEqual(
      pagerOf(file),
      { ...(at > 0 && { Previous: order[at - 1] }), ...(at < order.length - 1 && { Next: order[at + 1] }) },
      `${relative(site, file)}'s pager`,
    );
  }
});
