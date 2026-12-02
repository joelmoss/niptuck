# Icons

The extension's icons live in `extension/icons/`. `niptuck.svg` is the master (32 px and up, and
the side panel's favicon); `niptuck-16.svg` is the 16 px cut, without the rounded joins, so its
edges stay on whole pixels. Rebuild the PNGs and the favicon from the repo root with `rsvg-convert`
and ImageMagick:

```sh
cd extension/icons
rsvg-convert -w 16 niptuck-16.svg -o icon-16.png
rsvg-convert -w 32 niptuck.svg -o icon-32.png
rsvg-convert -w 48 niptuck.svg -o icon-48.png
# Chrome's 128 px icon is 96 px of artwork with 16 px of transparent padding.
rsvg-convert -w 96 niptuck.svg | magick - -background none -gravity center -extent 128x128 icon-128.png
magick icon-16.png icon-32.png icon-48.png favicon.ico
magick mogrify -strip *.png
```

## Logo

`docs/logo/niptuck-logo.svg` (for light backgrounds) and `niptuck-logo-dark.svg` put the icon beside
the wordmark: Geist SemiBold, lowercase, tracked −3%, its ink centred on the tile. The letters are
outlines, not text, so the logo shows the same everywhere, including in a README image, which
can't load web fonts.

Keep notes like this one out of `extension/`: the binary embeds that whole folder.
