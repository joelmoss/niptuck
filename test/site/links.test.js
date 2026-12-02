// The site in site/ is plain files served by GitHub Pages under /niptuck/.
// Every internal link must reach a file, and every #fragment an id on that page.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync, readdirSync, existsSync, statSync } from "node:fs";
import { join, dirname, relative, resolve } from "node:path";

const root = resolve(import.meta.dirname, "../../site");

function pages(dir) {
  return readdirSync(dir, { withFileTypes: true }).flatMap((e) => {
    const p = join(dir, e.name);
    if (e.isDirectory()) return pages(p);
    return e.name.endsWith(".html") ? [p] : [];
  });
}

const ids = (html) => new Set([...html.matchAll(/\sid="([^"]+)"/g)].map((m) => m[1]));

// A link resolved like Pages does: a folder serves its index.html; /niptuck/ is site/.
function target(from, href) {
  let path = href.startsWith("/niptuck/") ? join(root, href.slice("/niptuck/".length)) : resolve(dirname(from), href);
  if (existsSync(path) && statSync(path).isDirectory()) path = join(path, "index.html");
  return path;
}

for (const file of pages(root)) {
  test(`links in ${relative(root, file)} resolve`, () => {
    const html = readFileSync(file, "utf8");
    // href and src are URLs; the ARIA and invoker attributes name ids on this page.
    const refs = [...html.matchAll(/\s(href|src|commandfor|aria-controls|aria-labelledby)="([^"]*)"/g)].map(
      ([, attr, value]) => (attr === "href" || attr === "src" ? value : `#${value}`),
    );
    for (const ref of refs) {
      if (/^(https?:|mailto:|data:)/.test(ref)) continue;
      const [path, hash] = ref.split("#");
      const page = path ? target(file, path) : file;
      assert.ok(existsSync(page), `${ref} → ${relative(root, page)} is missing`);
      if (hash && page.endsWith(".html")) {
        assert.ok(ids(readFileSync(page, "utf8")).has(hash), `${ref}: no id "${hash}" in ${relative(root, page)}`);
      }
    }
  });
}

test("the site's favicon is the extension's icon", () => {
  assert.equal(
    readFileSync(join(root, "assets/icon.svg"), "utf8"),
    readFileSync(resolve(root, "../extension/icons/niptuck.svg"), "utf8"),
  );
});
