---
name: Niptuck
description: Point at any element on your dev server, describe a tweak, and your Claude Code session makes the change.
colors:
  paper: "#ffffff"
  ink: "#1f2328"
  ink-2: "#4a5058"
  grid: "#eef1f4"
  rule: "#d6dae0"
  wash: "#f6f7f9"
  line: "#3b5bdb"
  line-soft: "#c9d2f4"
  cloud: "#ff8a3d"
  on-cloud: "#1f2328"
  status-sent: "#6d4fd0"
  status-working: "#b86e00"
  status-question: "#2563d9"
  status-done: "#2b8a3e"
  status-ended: "#6b7280"
  paper-dark: "#12151a"
  ink-dark: "#e7e9ec"
  ink-2-dark: "#a6adb6"
  grid-dark: "#191d23"
  rule-dark: "#2c323b"
  wash-dark: "#1a1e25"
  line-dark: "#748ffc"
  line-soft-dark: "#2c3656"
  status-sent-dark: "#a18df0"
  status-working-dark: "#f2a531"
  status-question-dark: "#6ea1ff"
  status-done-dark: "#51cf66"
  status-ended-dark: "#9aa1ab"
  brand-tile-dark: "#2c323b"
  brand-tile-edge-dark: "#5b6470"
typography:
  display:
    fontFamily: "Geist, ui-sans-serif, system-ui, sans-serif"
    fontSize: "clamp(2.5rem, min(7.8vw, 12vh), 7rem)"
    fontWeight: 600
    lineHeight: 0.98
    letterSpacing: "-0.04em"
  headline:
    fontFamily: "Geist, ui-sans-serif, system-ui, sans-serif"
    fontSize: "clamp(2.5rem, 5vw, 4rem)"
    fontWeight: 600
    lineHeight: 0.98
    letterSpacing: "-0.04em"
  section:
    fontFamily: "Geist, ui-sans-serif, system-ui, sans-serif"
    fontSize: "clamp(1.9rem, 3.6vw, 3rem)"
    fontWeight: 600
    lineHeight: 1.05
    letterSpacing: "-0.035em"
  section-docs:
    fontFamily: "Geist, ui-sans-serif, system-ui, sans-serif"
    fontSize: "clamp(1.625rem, 2.6vw, 2.125rem)"
    fontWeight: 600
    lineHeight: 1.05
    letterSpacing: "-0.035em"
  title:
    fontFamily: "Geist, ui-sans-serif, system-ui, sans-serif"
    fontSize: "1.25rem"
    fontWeight: 600
    lineHeight: 1.25
    letterSpacing: "-0.015em"
  lede:
    fontFamily: "Geist, ui-sans-serif, system-ui, sans-serif"
    fontSize: "clamp(1.125rem, 1.55vw, 1.375rem)"
    fontWeight: 400
    lineHeight: 1.5
  body:
    fontFamily: "Geist, ui-sans-serif, system-ui, sans-serif"
    fontSize: "1.0625rem"
    fontWeight: 400
    lineHeight: 1.6
  body-small:
    fontFamily: "Geist, ui-sans-serif, system-ui, sans-serif"
    fontSize: "0.9375rem"
    fontWeight: 400
    lineHeight: 1.45
  wordmark:
    fontFamily: "Geist, ui-sans-serif, system-ui, sans-serif"
    fontSize: "1.375rem"
    fontWeight: 600
    lineHeight: 1
    letterSpacing: "-0.03em"
  label:
    fontFamily: "Geist Mono, ui-monospace, SF Mono, Menlo, monospace"
    fontSize: "0.75rem"
    fontWeight: 500
    lineHeight: 1
    letterSpacing: "0.06em"
  zone:
    fontFamily: "Geist Mono, ui-monospace, SF Mono, Menlo, monospace"
    fontSize: "0.6875rem"
    fontWeight: 400
  code:
    fontFamily: "Geist Mono, ui-monospace, SF Mono, Menlo, monospace"
    fontSize: "0.9em"
    fontWeight: 400
    fontFeature: "liga 0"
rounded:
  none: "0px"
  focus: "2px"
  sm: "3px"
  md: "4px"
  full: "50%"
spacing:
  sheet-pad: "28px"
  sheet-pad-narrow: "18px"
  gutter: "clamp(20px, 4vw, 56px)"
  grid-module: "40px"
  section: "clamp(64px, 10vw, 128px)"
components:
  button-primary:
    backgroundColor: "{colors.ink}"
    textColor: "{colors.paper}"
    typography: "{typography.body-small}"
    rounded: "{rounded.md}"
    padding: "0 18px"
    height: "44px"
  button-primary-hover:
    backgroundColor: "transparent"
    textColor: "{colors.ink}"
  button-quiet:
    backgroundColor: "transparent"
    textColor: "{colors.ink}"
    rounded: "{rounded.md}"
    padding: "0 18px"
    height: "44px"
  button-quiet-hover:
    backgroundColor: "{colors.ink}"
    textColor: "{colors.paper}"
  button-pressed:
    backgroundColor: "{colors.cloud}"
    textColor: "{colors.on-cloud}"
  copy-button:
    backgroundColor: "{colors.paper}"
    textColor: "{colors.ink}"
    rounded: "{rounded.md}"
    size: "36px"
  title-block:
    backgroundColor: "{colors.paper}"
    textColor: "{colors.ink}"
    rounded: "{rounded.none}"
    padding: "10px 16px"
  keynote:
    textColor: "{colors.line}"
    rounded: "{rounded.full}"
    size: "28px"
  tooltip:
    backgroundColor: "{colors.ink}"
    textColor: "{colors.paper}"
    rounded: "{rounded.sm}"
    padding: "3px 8px"
---

# Design System: Niptuck

## Overview

**Creative North Star: "Redline Review Set"**

Every page is a drawing sheet under review. The page is bounded by an ink sheet border, the margin carries zone letters and numbers, an indigo inner frame holds the content, and the content sits on a 40 px hairline drawing grid. Niptuck's tweaks appear the way revisions appear on an architect's set: an orange scalloped cloud drawn around what changed, a numbered delta on the cloud's corner, and a revision table that logs each one. The footer is the drawing's title strip; the docs are the set's other sheets, listed in a drawing index with sheet numbers.

The system is flat, ruled and precise. Structure comes from line weight, not from fills or shadows: a 1.5 px ink border means "a thing you act on" (the sheet, the title block, the commands box), a 1 px indigo hairline means "the drawing's construction" (frame, header and table rules), and a soft indigo or grey hairline divides cells inside a box. One sans family carries everything readable; its mono sibling carries commands, numbers and drawing labels. Orange is rare and always means a revision or the current place. The same sheet runs quieter in the docs: a comfortable measure, the grid fainter behind translucent paper, deltas only on notes.

The site ships both a light sheet (white paper, ink lines) and a dark sheet (near-black paper, light ink, a brighter indigo) from the same tokens. Orange and its ink numerals stay the same in both.

**Key Characteristics:**
- An ink sheet border, zone marks in the margin and an indigo frame on a 40 px drawing grid, on every page including 404.
- Orange revision clouds and filled delta triangles, numbered in ink, mark only what changed.
- Square, ruled containers; small radii only on the controls in your hand.
- Geist SemiBold display tracked tight; Geist Mono for commands, zone letters, sheet numbers and schedule headings.
- Flat: no shadows anywhere, no gradient fills.
- Real product status labels with their own status colours, never invented states.

## Colors

A drafting palette: white paper and near-black ink, one indigo for the drawing's construction, one orange for revisions, and five status colours borrowed from the product's card.

### Primary
- **Redline Orange** (cloud): revision clouds, delta triangles, the text-selection highlight, the underline of the current nav item, the left bar of the current section in the docs index, the pressed "Try it" button, a failed-copy border, the tint on a freshly logged revision row (16% mix), and the folded corner of the mark. Text on it is ink (on-cloud), never white.

### Secondary
- **Drafting Indigo** (line): the inner frame, the rule under the header and above the title strip, table and caption rules, zone letters, keynote circles, list markers, link underlines and focus rings. It is construction, not action.
- **Indigo Hairline** (line-soft): the quiet dividers inside a ruled box: zone ticks, cells of the title strip and title block, between flow parts and notes, the docs index rules, nav hover underline, and chip borders.

### Tertiary
- **Status colours** (status-sent, status-working, status-question, status-done, status-ended): only as the 8 px dot before a status label, matched to the product's card: Waiting for a session and Claude has it (sent), Claude is working on it (working), Claude has a question (question), Change saved (done), Declined and Withdrawn (ended). The copy button's done tick also uses status-done.

### Neutral
- **Paper** (paper): the sheet, and the fill of every box laid over the grid.
- **Sheet Ink** (ink): text, the sheet border, the title block and commands box border, the primary button, tooltips and the pick hint. Also the mark's tile in light mode.
- **Graphite** (ink-2): secondary text: ledes, notes, captions, schedule headers, tile labels, placeholders.
- **Grid Line** (grid): the 40 px drawing grid only.
- **Rule Grey** (rule): borders on inline code, snippets and copy buttons, and row rules inside tables.
- **Wash** (wash): the fill of inline code, code blocks and snippets.

### Named Rules
**The Redline Rule.** Orange marks what changed, what is current, or what needs attention right now. It never fills a button at rest, never decorates, and is never used as text colour on paper.

**The Construction Rule.** Indigo is the drawing's linework. The primary action is ink, not indigo; indigo never fills a control.

**The Real Status Rule.** Status colours appear only beside the product's own status labels, one colour per label as the card uses it.

## Typography

**Display Font:** Geist (with ui-sans-serif, system-ui)
**Body Font:** Geist (with ui-sans-serif, system-ui)
**Label/Mono Font:** Geist Mono (with ui-monospace, SF Mono, Menlo)

**Character:** One grotesque in two cuts, like lettering on a drawing: SemiBold display set tight and large for the headline, plain text at a generous 1.6 line height, and the mono cut for anything you would find stencilled on a sheet (zone letters, sheet numbers, REV, schedule headings) or type into a terminal. Geist is also the wordmark's face.

### Hierarchy
- **Display** (600, up to 7rem / 112 px, 0.98, -0.04em): the landing headline only, one per site. It scales with the viewport's width and, capped at 12vh, its height. On a short wide sheet (up to 920 px tall) it caps at 9vh and at the width of the left column, staying on two lines, and the title block rises beside it, so a 1280 by 720 screen still shows the lede, Try it and the install commands.
- **Headline** (600, up to 4rem, 0.98, -0.04em): a docs page title. The 404 title uses the same treatment at up to 4.5rem.
- **Section** (600, up to 3rem on the landing, up to 2.125rem in the docs, 1.05, -0.035em): section headings, balanced.
- **Title** (600, 1.25rem, 1.25, -0.015em): part and note headings, docs subheadings. Smaller boxed headings (the title block) step down to 1.125rem.
- **Lede** (400, up to 1.375rem on the landing, 1.25rem in docs, 1.5, graphite): the sentence under a headline; 36ch on the landing.
- **Body** (400, 1.0625rem, 1.6): running text; docs content holds a 72ch measure, section intros 58ch, notes 46ch.
- **Body small** (400, 0.9375rem, 1.45): tables, captions and notes beside diagrams.
- **Label** (Geist Mono 500, 0.75rem, 0.06em, uppercase, graphite): schedule column heads, the revision table caption, title-strip field names, the drawing index title, pager direction.
- **Zone** (Geist Mono 400, 0.6875rem, indigo): margin zone letters and numbers.
- **Code** (Geist Mono, 0.9em, ligatures off): commands, inline code, keynote and sheet numbers.

### Named Rules
**The Two Cuts Rule.** Geist and Geist Mono are the whole type system. Mono is for commands, numbers and drawing labels, never for headings or running text.

**The Stencil Label Rule.** Uppercase mono labels name a field or a column on the sheet (REV, PROJECT, VERSION, DRAWING INDEX). They never sit above a heading as a kicker.

## Layout

The page is one sheet: a 12 px margin (6 px on phones), a 1.5 px ink border, then a 28 px band on every side (18 px on phones) holding zone marks, A to H across the top and bottom and numbers down the sides, divided by indigo-hairline ticks. On phones the side bands collapse and only the first four letters show. Inside sits the indigo frame, a column with the header (62 px on one line, `--header-h`), the content and the title strip, the strip pushed to the bottom so the sheet always fills the viewport. The landing hero takes the rest of the first screen below the header, with the title block at its foot.

The frame's background is the drawing grid: 40 px square, 1 px grid-line rules. Landing sections lay paper at 55% over it and docs pages at 70%, so the grid stays visible but faint behind text; boxed elements (tables, title block, notes, flow, pager) are solid paper.

Horizontal space comes from one fluid gutter (20 to 56 px). Landing sections breathe at 64 to 128 px vertically and are separated by an indigo rule. The docs are a two-column set: a 272 px drawing index (sticky, each page with a sheet number such as D-01, its sections below in a hairline-ruled list) and the page at a 72ch measure.

Breakpoints are content-led: 1080 px stacks the landing's two-column compositions, 900 px folds the docs index into a toggle above the page, 860 px stacks the three-part flow and the wire diagram, 720 px narrows the sheet and wraps commands at their spaces instead of scrolling them.

### Named Rules
**The Whole Sheet Rule.** Every page, 404 included, is a full sheet: border, zone marks, frame, header and title strip. Content never sits outside the frame.

## Elevation & Depth

There are no shadows. Depth is line weight and layering on paper: the grid is the ground, translucent paper lifts text off it, solid paper boxes with a hairline or ink border sit above that, and the revision layer (clouds and deltas) draws on top of everything as linework. Floating things of the sheet's own (the copy tooltip) separate by an ink fill, never by a shadow. The demo's card, outline and pick hint are the product's, not the sheet's: see Tweak card. Even the keyboard keys get their depth from a 2 px bottom border.

### Named Rules
**The Flat Sheet Rule.** No box-shadow, no drop-shadow, no gradient fill anywhere. The drawing grid's two hairline layers are the only gradients in the system, and they draw lines, not blends.

**The Line Weight Rule.** 1.5 px ink is a boundary you act inside (sheet, title block, commands box, wire nodes, primary button); 1 px indigo is construction; 1 px indigo-hairline or rule grey divides within a box.

## Shapes

Drawing containers are square: the sheet, frame, tables, title block, title strip, flow, notes, commands box and pager have no radius. Small radii belong to things you hold or press: buttons, inline code, keys, copy buttons and text fields (4 px), chips and the tooltip (3 px), focus rings (2 px). Circles are reserved for keynotes (28 to 30 px, 1.5 px indigo ring, mono numeral) and the 8 px status dots.

The revision marks have their own geometry: a cloud is a closed run of semicircular scallops around the text's box, 24 to 40 px across, scaled to the text height, 2.25 px orange stroke (3 px around display text); a delta is a filled orange triangle with rounded joins, 34 by 30 px (52 by 46 px beside display text), its number in bold mono ink. The mark is a 16-unit tile with a 3.5 unit radius, a white pointer and an orange folded corner.

## Components

### Buttons
Ink, square-shouldered and plain.
- **Shape:** gently squared corners (4 px), 1.5 px ink border, at least 44 px tall.
- **Primary:** ink fill, paper text, SemiBold 0.9375rem, 18 px side padding. Hover empties the fill to transparent and turns the text ink (0.15 s).
- **Quiet:** the inverse: transparent with ink text, filling with ink on hover.
- **Pressed toggle:** a pressed button (the demo's "Try it") fills with orange, text in ink.

### Commands
The install commands, always with a copy button.
- **Row:** a mono command (0.875 to 1.125rem) beside a 36 px square copy button (44 px on touch screens) with a 4 px radius and a rule-grey border that turns ink on hover. A copied state swaps the copy icon for a status-done tick and announces "Copied" in an ink tooltip; a failed copy borders the button in orange.
- **Containers:** the landing's two title blocks and the docs' command box are 1.5 px ink boxes with rule-grey rows between commands.

### Title block
The landing's primary action, drawn as a drawing's title block: a 1.5 px ink box, an identity row with the mark and wordmark beside a REV cell, a heading row, one ruled row per command, and a foot with the next step. Cells are divided by indigo and indigo-hairline rules. The hero's sits at the foot of the first screen. A second closes the page in the sheet's bottom right corner, as on a drawing: its identity row adds a REVISIONS cell that counts the revisions made on the sheet (the headline's and every tweak sent in the demo and not withdrawn), and its rows hold both commands and the extension step, linked to the docs. On phones its identity row puts the mark on a line of its own.

### Title strip
Every page's footer: an auto-fitting row of cells (180 px minimum), each a mono uppercase field name over its value, divided by indigo hairlines, with an indigo rule above. It holds the project mark, version, docs link, source and licence.

### Schedules (tables)
- **Style:** solid paper in a 1 px indigo box, a SemiBold caption ruled off in indigo, mono uppercase graphite column heads with an indigo rule under them, rule-grey row lines, tabular numerals, 10 by 14 px cells.
- **Revision table:** REV, DESCRIPTION, STATUS, with a mono rev column and status labels; a new row arrives tinted orange and fades. Fixed columns and one line a row (a long description ends in an ellipsis), so a ticking status never moves it. A row describes the revision as a drawing does: the request while it's open, then what was changed once it's saved. On the wide sheet, where it sits above the headline, it keeps its first height and scrolls to each new revision under a pinned caption and column heads, so the headline never moves; stacked on narrow sheets, it sits straight after Try it, so a tweak's status ticks within sight, and grows.
- **General notes:** the landing's "You stay in charge" list, a schedule beside its heading: a mono uppercase GENERAL NOTES caption, then numbered notes in one column, divided by indigo hairlines. The heading stays in view beside it on wide sheets.

### Status labels
An 8 px dot in the status colour followed by the product's own label in medium weight. Labels are never invented or paraphrased.

### Navigation
- **Header:** the wordmark (mark at 30 px, "niptuck" in SemiBold) left, links right, on paper with an indigo rule beneath. Links are medium 0.9375rem with no underline; hover draws a 2 px indigo-hairline underline and the current page a 2 px orange one. External links carry a small drawn arrow.
- **Docs index:** each sheet as a mono indigo sheet number beside its title, rows divided by indigo hairlines; the current sheet goes SemiBold with an ink number; its sections hang below on a hairline, the one in view marked by a 2 px orange bar. Under 900 px the index folds behind a full-width toggle whose chevron rotates.
- **Pager:** previous and next sheet in a 1 px indigo box, a mono uppercase direction with the sheet number over a SemiBold title.

### Revision cloud and delta (signature)
The system's signature. A cloud draws its scallops on over 0.9 s on the expo-out curve; its delta drops 8 px into place 0.55 s later. Reduced motion shows both at their end state. The delta is a button that opens the tweak it numbers; on touch screens its hit area grows to 44 px. The landing headline keeps 96 px below it (72 px on phones) so a cloud and delta around the lede never touch its cloud. In the docs, a static delta heads each note.

### Tweak card (the product's own)
The demo shows the extension's real composer and card, not a drawing of them, so a developer sees on this page exactly what they'll see in their app. They are the one thing on the site outside this system: the extension's own stylesheet (`extension/content/overlay.js`, copied to `site/assets/card.css` by `npm run sync:card`, which `test/site/card.test.js` keeps in step), in a shadow root in the top layer, with the extension's markup, labels, statuses and icons (system font, 12 px radius, soft shadow, its own light and dark tokens). The hover outline and the pick hint come from the same stylesheet. The differences are the composer's tip line, which says what the simulation can do where the real one says ⇧-click adds an element, and on touch screens a pick hint that says tap and no key hints. The card is placed beside the picked element, below, above or to its left, whichever hides least of what the demo is showing: the picked element above all, then the title block, the revision log and the headline. When every place covers something and a short scroll would clear the place below, the page makes that scroll. The title block can't be picked; its install commands stay as they are. On touch screens the card's close and icon buttons keep their look and grow 44 px hit areas, set in the extension.

**The Real Card Rule.** Never restyle the demo's card to suit the sheet. Change the extension's card, run `npm run sync:card`, and the site follows.

### Notes
A delta beside the text in a 1 px indigo-hairline box on paper: what to watch for. Never decorative.

### Keynotes and steps
Numbered circles in 1.5 px indigo with a SemiBold mono indigo numeral, keying the three parts of the landing's flow and every step in the docs.

## Do's and Don'ts

### Do:
- **Do** put every page on the full sheet: ink border, zone marks, indigo frame on the 40 px grid, header and title strip.
- **Do** separate with line weight: 1.5 px ink around what you act in, 1 px indigo for construction, hairlines inside a box.
- **Do** reserve orange for revisions and the current place, and set any text on orange in ink.
- **Do** make the primary action an ink button with a 4 px radius, at least 44 px tall.
- **Do** set commands in Geist Mono with a copy button, and let them wrap at their spaces on phones.
- **Do** use the product's real status labels with their status-colour dots.
- **Do** show every motion's end state at once under reduced motion.

### Don't:
- **Don't** add shadows or gradient fills; the drawing grid is the only gradient.
- **Don't** fill a control with indigo or use orange as text on paper.
- **Don't** round drawing containers (sheet, tables, title block, notes, pager); radii belong to handheld controls.
- **Don't** draw a cloud or delta around anything that did not change or that the reader need not watch for.
- **Don't** add a third typeface or set headings or running text in mono.
- **Don't** put an uppercase mono label above a heading as a kicker; labels name fields and columns.
