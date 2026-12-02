# Icons

The extension's icons live in `extension/icons/`. `niptuck.svg` is the master (32 px and up, and
the side panel's favicon); `niptuck-16.svg` is the 16 px cut, without the rounded joins, so its
edges stay on whole pixels. Rebuild the PNGs and the favicon from the repo root with `rsvg-convert`
and ImageMagick:

```sh
cd extension/icons
rsvg-convert -w 16 niptuck-16.svg -o icon-16.png
rsvg-convert -w 16 niptuck-16-dark.svg -o icon-16-dark.png
rsvg-convert -w 32 niptuck-dark.svg -o icon-32-dark.png
rsvg-convert -w 32 niptuck.svg -o icon-32.png
rsvg-convert -w 48 niptuck.svg -o icon-48.png
# Chrome's 128 px icon is 96 px of artwork with 16 px of transparent padding.
rsvg-convert -w 96 niptuck.svg | magick - -background none -gravity center -extent 128x128 icon-128.png
magick icon-16.png icon-32.png icon-48.png favicon.ico
magick mogrify -strip *.png
```

The `-dark` drawings are the toolbar icon in a dark browser theme, which the worker swaps in
(design.md § Toolbar button): the tile lifts to `#2c323b` with a 1 px `#5b6470` edge, inset so it
lands on whole pixels. After rebuilding `favicon.ico`, copy it to `site/assets/`.

`niptuck.svg` also carries a dark-mode rule: in a dark tab strip or side panel its tile lifts to
`#2c323b` with a `#5b6470` edge, as the site's logo does. `rsvg-convert` ignores it, so the PNGs are
always the light drawing.

## Website icons and share card

The site uses the same icon: `site/assets/icon.svg` and `favicon.ico` are copies of the extension's
(`test/site/` fails when they differ), so copy them across after rebuilding. The Apple touch icon is
the drawing on a square tile, since iOS rounds the corners itself:

```sh
cp extension/icons/niptuck.svg site/assets/icon.svg
cp extension/icons/favicon.ico site/assets/favicon.ico
rsvg-convert -w 180 docs/logo/apple-touch-icon.svg -o site/assets/apple-touch-icon.png
magick mogrify -strip site/assets/apple-touch-icon.png
```

The share card is `docs/logo/share-card.html`, rendered in headless Chrome with the site's own fonts
by `npm run render:share` into `site/assets/share-card.png` (1200×630, the pages' Open Graph and X
card) and `docs/logo/social-preview.png` (1280×640, the repo's social preview, uploaded by hand
under Settings → General → Social preview, since GitHub has no API for it).

## Logo

`docs/logo/niptuck-logo.svg` (for light backgrounds) and `niptuck-logo-dark.svg` put the icon beside
the wordmark: Geist SemiBold, lowercase, tracked −3%, its ink centred on the tile. The letters are
outlines, not text, so the logo shows the same everywhere, including in a README image, which
can't load web fonts.

Keep notes like this one out of `extension/`: the binary embeds that whole folder.
