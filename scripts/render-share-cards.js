// Renders Niptuck's share card (docs/logo/share-card.html) to its two PNGs:
// the site's Open Graph / X card and the GitHub repo's social preview.
//   npm run render:share
import puppeteer from "puppeteer";
import { resolve } from "node:path";
import { pathToFileURL } from "node:url";

const root = resolve(import.meta.dirname, "..");
const card = pathToFileURL(resolve(root, "docs/logo/share-card.html"));
const outputs = [
  { w: 1200, h: 630, path: "site/assets/share-card.png" },
  { w: 1280, h: 640, path: "docs/logo/social-preview.png" },
];

const browser = await puppeteer.launch();
try {
  const page = await browser.newPage();
  for (const { w, h, path } of outputs) {
    await page.setViewport({ width: w, height: h, deviceScaleFactor: 1 });
    await page.goto(`${card}?w=${w}&h=${h}`);
    await page.waitForSelector("body[data-ready]");
    await page.screenshot({ path: resolve(root, path), clip: { x: 0, y: 0, width: w, height: h } });
    console.log(`wrote ${path} (${w}×${h})`);
  }
} finally {
  await browser.close();
}
