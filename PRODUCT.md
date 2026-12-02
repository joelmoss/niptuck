# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Stack

The website (`site/`): static HTML and CSS, no build step, deployed to GitHub Pages from this repo
(the user's choice). The product itself is a Chrome extension (plain JS, Manifest V3), a Go binary
(bridge, CLI, hooks) and a Claude Code plugin.

## Users

Developers who build web apps with Claude Code. They have their app running on a dev server in
Chrome and a Claude Code session open in the app's repo. Their job: make small visual and copy
changes ("tweaks") without describing in words where an element is.

The website's audience is public developers who find Niptuck on GitHub or through a link, and the
people who already use it and need the docs.

## Product Purpose

Point at any element of your running web app in Chrome, describe a tweak, and the Claude Code
session that claimed the page makes the change in your source. You follow it in a card pinned to
the element, and you can undo it. Success: a tweak goes from pointing to a saved change without
leaving the page, and without the developer writing a locator.

## Positioning

Any app, no changes: Niptuck needs no SDK, script tag, build plugin or framework. It is a Chrome
extension plus your existing Claude Code session. It works on any web app; on React, Vue 3 and
Svelte development builds, Rails template annotations and Proscenium it also finds the exact
source, and on anything else it gives Claude search clues and the page's CSS rules.

## Operating Context

- A dev server (any framework) on localhost or a dev domain, open in Chrome 116+ with the extension
  loaded unpacked (Developer mode on).
- A Claude Code session in the app's repo that ran `/niptuck <url>` to claim the pages.
- Gestures: ⌥-click to pick, ⇧-click to add elements, ⌥-drag for an area, select text to point at
  text. Shortcuts ⌥⇧C (pick), ⌥⇧N (side panel), ⌥⇧H (pins).
- The card's statuses: Waiting for a session, Claude has it, Claude is working on it, Claude has a
  question, Change saved, Declined, Withdrawn.

## Capabilities and Constraints

- Local bridge on 127.0.0.1 (default port 47391); state in `~/.local/state/niptuck/`.
- The brief (request, element markup, styles, screenshot path, source locations) goes to the
  user's Claude Code session, and so to the service it uses. Niptuck itself has no telemetry and no
  server.
- Undo is recorded per tweak, all or nothing, kept 7 days after a tweak is resolved.
- Changes are never committed for the user.
- Platforms: macOS (arm64, Intel), Linux (x64, arm64); Windows x64 is built but untested. Chrome
  only. Claude Code only.
- Release: the site documents Niptuck as published (v0.1.0, installed with
  `/plugin marketplace add joelmoss/niptuck` then `/plugin install niptuck@niptuck`).
- Not in v1: Chrome Web Store listing, picking inside iframes, Redo, other agents.

## Brand Commitments

- Name: Niptuck, written "niptuck" in the wordmark.
- Icon: the folded pointer, a white pointer with its corner folded in orange `#ff8a3d` on an ink
  `#1f2328` tile (`extension/icons/`, `docs/logo/`). Wordmark: Geist SemiBold, lowercase, tracked
  −3%. Indigo `#3b5bdb` is the product UI's accent, not part of the mark.
- Voice: plain, direct, specific; the product's own UI copy is short sentences in plain English.
- Licence: MIT, © 2026 Joel Moss.

## Evidence on Hand

- The product's real UI text (card statuses, side panel, messages): `extension/content/describe.js`,
  `extension/content/card.js`, `extension/panel/`.
- The architecture and behaviour: `README.md`, `docs/design.md` (the internal design spec, not a
  visual design system).
- No testimonials, users, metrics, screenshots or videos exist. Do not invent any.

## Product Principles

1. Zero changes to the app: nothing to add to the codebase to use it.
2. The developer stays in control: every change is visible in a card, undoable, never committed.
3. Local first: the browser talks only to a bridge on 127.0.0.1; page content leaves only as the
   brief to the developer's own Claude session.
4. Point, don't describe: the element is the locator.

## Accessibility & Inclusion

WCAG 2.2 AA for the website. Keyboard equivalents for every gesture shown (⌥ is Alt on Windows and
Linux).
