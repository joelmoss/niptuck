// Share previews and icons: every page but the 404 says where it lives and
// carries the share card, and every page links the full icon set.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync, readdirSync, existsSync } from "node:fs";
import { join, relative, resolve } from "node:path";

const root = resolve(import.meta.dirname, "../../site");
const BASE = "https://developwithstyle.com/niptuck/";
const pages = readdirSync(root, { recursive: true })
  .filter((name) => name.endsWith(".html"))
  .map((name) => join(root, name));

const meta = (html, key) =>
  html.match(new RegExp(`<meta (?:property|name)="${key}" content="([^"]*)">`))?.[1];

// A page's public address: site/docs/using/index.html is BASE + docs/using/.
const address = (file) => BASE + relative(root, file).replace(/index\.html$/, "");

for (const file of pages.filter((f) => !f.endsWith("404.html"))) {
  test(`${relative(root, file)} has a share preview`, () => {
    const html = readFileSync(file, "utf8");
    assert.equal(meta(html, "og:url"), address(file));
    assert.match(html, new RegExp(`<link rel="canonical" href="${address(file)}">`));
    assert.equal(meta(html, "og:title"), html.match(/<title>([^<]*)<\/title>/)[1]);
    assert.equal(meta(html, "og:description"), meta(html, "description"));
    const image = meta(html, "og:image");
    assert.ok(image?.startsWith(BASE), "og:image is an absolute address on the site");
    assert.ok(existsSync(join(root, image.slice(BASE.length))), `${image} is in site/`);
    assert.equal(meta(html, "twitter:card"), "summary_large_image");
  });
}

for (const file of pages) {
  test(`${relative(root, file)} links the favicon, its fallback and the touch icon`, () => {
    const html = readFileSync(file, "utf8");
    for (const [rel, name] of [["icon", "favicon.ico"], ["icon", "icon.svg"], ["apple-touch-icon", "apple-touch-icon.png"]]) {
      assert.match(html, new RegExp(`<link rel="${rel}" href="[^"]*assets/${name.replace(".", "\\.")}"`), `${rel} ${name}`);
    }
  });
}

test("the site's favicon.ico is the extension's", () => {
  assert.deepEqual(
    readFileSync(join(root, "assets/favicon.ico")),
    readFileSync(resolve(root, "../extension/icons/favicon.ico")),
  );
});
