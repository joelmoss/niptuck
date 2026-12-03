---
version: 1
slug: "site-index-html"
primary_target: "site/index.html"
related_targets: ["site/docs/index.html"]
---

# Niptuck website: landing page and docs

Scope: `site/index.html` (landing, Persuade) and `site/docs/` (four docs pages, Read), one world.
Plain HTML/CSS, a little JS, no build step; GitHub Pages under `/niptuck/`, so every link is relative.

Audience: public developers who use Claude Code. Job on the landing: understand Niptuck in seconds,
try it on the page, copy the two install commands. Job in the docs: get installed, then look things
up (gestures, statuses, messages, how it works).

Proof: a live on-page demo, labelled as a simulation; no testimonials, numbers or screenshots exist.
Avoid: AI hype, surgery puns, the generic SaaS template (hero + three cards + logos + pricing).
Release: documented as published; the version comes from the release.

## Direction contract

THESIS: Every page is a drawing under review. The site is one drawing sheet and Niptuck's tweaks are
its revisions: orange clouds, numbered deltas, a revision table. It refuses the dark developer-tool
hero with a product screenshot and three feature cards.

OWN-WORLD: White sheet on a 40 px hairline drawing grid (#e3e6ea); ink #1f2328 sheet border with an
indigo #3b5bdb inner frame, zone letters and numbers in the margins; orange #ff8a3d scalloped
revision clouds and filled delta triangles numbered in white; a ruled title block holding the mark
and the install commands; a REV / DESCRIPTION / STATUS revision table using the product's real
status labels. Geist SemiBold display tracked tight, Geist text, Geist Mono for commands and zone
labels. Flat fills and hairlines only: no shadows, no gradients.

STORY: The visitor reads what Niptuck is in one line, points at anything on the sheet and watches a
cloud, a delta and a card appear, the status runs to Change saved and the element really changes.
They believe it works on any app without changes, then copy the two install commands.

FIRST VIEWPORT: The sheet frame fills the viewport. Headline "Point at it. Say what to change." at
about 112 px, left, clouded with delta 1. Revision table top right, logging the demo's tweaks. The
lede under the headline, then "⌥-click anything on this sheet" (tap on touch). The primary action,
the title block with both commands and Copy, sits bottom right (after the lede on phones).

FORM: Redline review set, position 1 on my ordered list (chosen as Impeccable's pick);
seed:48cc35a9810ce198. Signature interaction: the pick-and-revise demo on the page itself. Motion
grammar: a cloud draws its scallops on, the delta drops in, the status steps through its labels;
reduced motion shows each end state at once.

FINISH: unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance

## Docs (Read)

Same sheet, quieter: the title block becomes the header, the sidebar is the drawing index (one
sheet number per page), the grid stays faint behind a comfortable measure. Clouds and deltas mark
only what changed or what to watch for (notes), never decoration.
