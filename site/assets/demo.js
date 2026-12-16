// The landing page's demo: pick anything on the sheet, describe a tweak, and
// watch a simulated card run through Niptuck's real statuses while the
// element changes. Everything happens in this page; nothing is sent anywhere.
(() => {
  const main = document.getElementById("main");
  const revsBody = document.getElementById("revs-body");
  const tryIt = document.getElementById("try-it");
  if (!main || !revsBody || !tryIt) return;

  const reduceMotion = matchMedia("(prefers-reduced-motion: reduce)");
  // On a touchscreen there are no keys to hint at: you tap.
  const touch = matchMedia("(pointer: coarse)");
  const PICKABLE =
    "a, h1, h2, h3, p, li, th, td, caption, figcaption, pre, kbd, .button, .wire-node, .keynote";
  const SVG = "http://www.w3.org/2000/svg";

  const layer = document.createElement("div");
  layer.className = "revisions";
  document.body.append(layer);

  // The card, the hover outline and the pick hint are the extension's own: its
  // overlay stylesheet (assets/card.css, a copy kept by scripts/sync-site-card.js)
  // in a shadow root in the top layer, as on a real page.
  const host = document.createElement("niptuck-demo");
  host.setAttribute("popover", "manual");
  const root = host.attachShadow({ mode: "open" });
  const sheet = new CSSStyleSheet();
  root.adoptedStyleSheets = [sheet];
  // Shown only once its stylesheet is in, so the browser's own popover box never
  // flashes up; if the stylesheet can't load, the demo stays off.
  let ready = false;
  fetch(new URL("card.css", document.currentScript.src))
    .then((response) => {
      if (!response.ok) throw new Error(`card.css: HTTP ${response.status}`);
      return response.text();
    })
    .then((css) => {
      sheet.replaceSync(css);
      document.body.append(host);
      host.showPopover?.();
      ready = true;
    })
    .catch((err) => {
      console.warn("Niptuck demo is off:", err);
      tryIt.disabled = true;
      const note = document.getElementById("try-note");
      if (note) note.textContent = "The demo didn't load. Reload the page to try it.";
    });
  // Keys typed in the card stay in it, as in the extension, except esc, which closes it.
  for (const type of ["keyup", "keypress", "input", "beforeinput"]) root.addEventListener(type, (e) => e.stopPropagation());

  const tweaks = new Map();
  let nextNumber = 2;
  let picking = false;
  let altHeld = false;
  let hovered = null;
  let openCard = null;
  let hint = null;

  // ---- Clouds and deltas ----

  function textRect(el) {
    const range = document.createRange();
    range.selectNodeContents(el);
    const r = range.getBoundingClientRect();
    return r.width > 0 && r.height > 0 ? r : el.getBoundingClientRect();
  }

  // Scallops grow with the text they ring, between 24 and 40 px across.
  function scallops(w, h, unit) {
    const nx = Math.max(2, Math.round(w / unit));
    const ny = Math.max(1, Math.round(h / unit));
    const rx = w / (2 * nx);
    const ry = h / (2 * ny);
    let d = "M0 0";
    for (let i = 0; i < nx; i++) d += ` a${rx} ${rx} 0 0 1 ${2 * rx} 0`;
    for (let i = 0; i < ny; i++) d += ` a${ry} ${ry} 0 0 1 0 ${2 * ry}`;
    for (let i = 0; i < nx; i++) d += ` a${rx} ${rx} 0 0 1 ${-2 * rx} 0`;
    for (let i = 0; i < ny; i++) d += ` a${ry} ${ry} 0 0 1 0 ${-2 * ry}`;
    return d;
  }

  function makeMarks(tweak, { draw = true, interactive = true } = {}) {
    const svg = document.createElementNS(SVG, "svg");
    svg.setAttribute("class", "cloud");
    svg.setAttribute("aria-hidden", "true");
    svg.append(document.createElementNS(SVG, "path"));

    const delta = document.createElement(interactive ? "button" : "span");
    delta.className = "delta";
    if (interactive) {
      delta.type = "button";
      delta.setAttribute("aria-label", `Open tweak ${tweak.n}`);
      delta.addEventListener("click", () => openCardFor(tweak));
    } else {
      delta.setAttribute("aria-hidden", "true");
      delta.dataset.static = "";
    }
    delta.innerHTML =
      '<svg viewBox="0 0 34 30" aria-hidden="true"><path d="M17 1.5 L32.5 28.5 L1.5 28.5 Z" fill="#ff8a3d" stroke="#ff8a3d" stroke-width="2" stroke-linejoin="round"/></svg>';
    const label = document.createElement("span");
    label.textContent = tweak.n;
    delta.append(label);

    if (parseFloat(getComputedStyle(tweak.el).fontSize) >= 64) {
      svg.dataset.size = delta.dataset.size = "lg";
    }
    if (draw && !reduceMotion.matches) {
      svg.dataset.draw = "";
      delta.dataset.draw = "";
    }
    layer.append(svg, delta);
    tweak.cloud = svg;
    tweak.delta = delta;
    watch.observe(tweak.el);
    place(tweak); // now, so its draw-on animation knows its length
    placeAll();
  }

  function place(tweak) {
    if (!tweak.cloud) return;
    const r = textRect(tweak.el);
    const unit = Math.min(40, Math.max(24, r.height / 6));
    const pad = unit / 2;
    // Keep the cloud, scallops and all, inside the sheet's frame.
    const frame = (tweak.el.closest(".frame") || document.documentElement).getBoundingClientRect();
    const bulge = unit / 2 + 2;
    const left = Math.max(r.left - pad, frame.left + bulge);
    const right = Math.min(r.right + pad, frame.right - bulge);
    const x = left + scrollX;
    const y = r.top + scrollY - pad;
    const w = right - left;
    const h = r.height + pad * 2;
    // Mid-layout (a viewport resize, say) the text can measure as nothing: wait for the next placement.
    if (w <= 0 || h <= 0) return;
    // An element revised more than once keeps one cloud, the latest, with its
    // deltas side by side along the top, oldest on the left, as on a drawing.
    const same = [...tweaks.values()].filter((t) => t.el === tweak.el && t.cloud).sort((a, b) => a.n - b.n);
    const later = same.length - 1 - same.indexOf(tweak);
    const svg = tweak.cloud;
    svg.style.visibility = later ? "hidden" : "";
    svg.setAttribute("width", w);
    svg.setAttribute("height", h);
    svg.setAttribute("viewBox", `0 0 ${w} ${h}`);
    svg.style.left = `${x}px`;
    svg.style.top = `${y}px`;
    const path = svg.firstChild;
    path.setAttribute("d", scallops(w, h, unit));
    svg.style.setProperty("--len", Math.ceil(path.getTotalLength()));
    // The delta sits on the cloud's top-right corner, inside the frame.
    const dw = tweak.delta.offsetWidth;
    const dh = tweak.delta.offsetHeight;
    const corner = Math.min(x + w - dw * 0.4, frame.right + scrollX - dw - 4);
    tweak.delta.style.left = `${corner - later * (dw + 6)}px`;
    tweak.delta.style.top = `${y - dh * 0.85}px`;
  }

  function removeMarks(tweak) {
    tweak.cloud?.remove();
    tweak.delta?.remove();
    tweak.cloud = tweak.delta = null;
    // An earlier revision of the same element takes its cloud back.
    placeAll();
  }

  // Clouds follow their elements: placed again, once a frame at most, when
  // the page, the revision table or anything revised changes size, since any
  // of those can move what's below without the page itself growing.
  let queued = false;
  function placeAll() {
    if (queued) return;
    queued = true;
    requestAnimationFrame(() => {
      queued = false;
      for (const tweak of tweaks.values()) place(tweak);
      if (openCard) positionCard(openCard.tweak);
    });
  }
  const watch = new ResizeObserver(placeAll);
  watch.observe(document.body);
  if (revsBody.closest("table")) watch.observe(revsBody.closest("table"));
  document.fonts?.ready.then(placeAll);

  // Revision 1 is the headline, already saved.
  const headline = document.querySelector("[data-revision='1']");
  if (headline) {
    const first = { n: 1, el: headline, done: true };
    tweaks.set(1, first);
    makeMarks(first, { interactive: false });
  }

  // ---- Picking ----

  function candidate(target) {
    if (!(target instanceof Element)) return null;
    // The install commands are what the demo leads to: they stay as they are.
    if (target.closest(".revisions, #try-it, .title-block")) return null;
    const el = target.closest(PICKABLE);
    return el && main.contains(el) ? el : null;
  }

  let outline = null;
  function setHover(el) {
    if (hovered === el) return;
    hovered = el;
    if (!el) {
      outline?.remove();
      outline = null;
      return;
    }
    outline ??= root.appendChild(h("div", "outline"));
    placeOutline();
  }
  function placeOutline() {
    if (!outline || !hovered) return;
    const r = hovered.getBoundingClientRect();
    Object.assign(outline.style, { left: `${r.left - 4}px`, top: `${r.top - 4}px`, width: `${r.width + 8}px`, height: `${r.height + 8}px` });
  }

  // The pick hint is one live region, there from the start and empty, so
  // filling it is announced.
  hint = h("div", "pick-hint");
  hint.setAttribute("role", "status");
  root.append(hint);

  function setPicking(on) {
    if (on && !ready) return;
    picking = on;
    document.body.classList.toggle("picking", on);
    tryIt.setAttribute("aria-pressed", String(on));
    tryIt.textContent = on ? "Cancel" : "Try it on this page";
    if (on) {
      if (touch.matches) hint.replaceChildren(h("span", "", "Tap what you want to tweak"));
      else hint.replaceChildren(h("span", "", "Click what you want to tweak"), h("kbd", "", "esc"));
      requestAnimationFrame(() => requestAnimationFrame(() => picking && hint.classList.add("shown")));
    } else {
      hint.classList.remove("shown");
      hint.replaceChildren();
      if (!altHeld) setHover(null);
    }
  }

  tryIt.setAttribute("aria-pressed", "false");
  // "Cancel" is shorter than "Try it on this page": keep the button's width so the note beside it stays put.
  document.fonts?.ready.then(() => (tryIt.style.minInlineSize = `${tryIt.offsetWidth}px`));
  tryIt.addEventListener("click", (event) => {
    if (picking) return setPicking(false);
    // From the keyboard there is no pointer to pick with: tweak the intro.
    if (event.detail === 0) return pick(document.querySelector(".lede"));
    setPicking(true);
  });

  document.addEventListener("keydown", (event) => {
    if (event.key === "Alt") altHeld = true;
    if (event.key === "Escape") {
      if (picking) setPicking(false);
      else if (openCard) closeCard({ cancel: true });
    }
  });
  document.addEventListener("keyup", (event) => {
    if (event.key === "Alt") {
      altHeld = false;
      if (!picking) setHover(null);
    }
  });
  addEventListener("blur", () => {
    altHeld = false;
    if (!picking) setHover(null);
  });

  document.addEventListener("pointermove", (event) => {
    altHeld = event.altKey;
    setHover(picking || altHeld ? candidate(event.target) : null);
  });

  document.addEventListener(
    "click",
    (event) => {
      if (!(picking || event.altKey)) return;
      const el = candidate(event.target);
      if (!el) {
        // ⌥-click on a link downloads it in Chrome: never on this sheet.
        if (event.altKey && event.target instanceof Element && event.target.closest("a")) event.preventDefault();
        return;
      }
      event.preventDefault();
      event.stopPropagation();
      pick(el);
    },
    true,
  );

  function pick(el) {
    if (!ready) return;
    setPicking(false);
    setHover(null);
    const existing = [...tweaks.values()].find((t) => t.el === el && !t.resolved && t.n !== 1);
    if (existing) return openCardFor(existing);
    const tweak = { n: nextNumber++, el, state: "compose", log: [], changes: null };
    tweaks.set(tweak.n, tweak);
    makeMarks(tweak);
    openCardFor(tweak);
  }

  // ---- What the element is called, like the product's chip ----

  // As the extension's describe.js names it: its kind, by tag, and its text.
  const KINDS = {
    a: "Link", button: "Button", h1: "Heading", h2: "Heading", h3: "Heading", p: "Paragraph",
    li: "List item", td: "Cell", th: "Cell", caption: "Caption", figcaption: "Caption",
  };
  function describe(el) {
    const first = (el.innerText || "").trim().split("\n")[0].replace(/\s+/g, " ");
    const text = first.length > 80 ? `${first.slice(0, 79)}…` : first;
    const kind = KINDS[el.localName];
    if (!text) return kind ?? "Element";
    return kind ? `${kind} “${text}”` : `“${text}”`;
  }

  // ---- The simulated session: what it can change ----

  const INTENTS = [
    { re: /\b(orange|highlight)/, plan: "an orange highlight", label: "gave it an orange highlight", apply: (el) => el.classList.add("rev-orange") },
    { re: /\b(indigo|blue)\b/, plan: "indigo text", label: "made it indigo", apply: (el) => el.classList.add("rev-indigo") },
    { re: /\b(bigger|larger|increase|grow)/, plan: "a larger size", label: "made it about a fifth bigger", apply: (el, cs) => (el.style.fontSize = `${parseFloat(cs.fontSize) * 1.2}px`) },
    { re: /\b(smaller|shrink|too loud|quieter|tone (it )?down)\b/, plan: "a smaller size", label: "made it smaller", apply: (el, cs) => (el.style.fontSize = `${parseFloat(cs.fontSize) * 0.84}px`) },
    { re: /\b(bold|bolder|heavier|stronger)\b/, plan: "a heavier weight", label: "made it bolder", apply: (el) => (el.style.fontWeight = "800") },
    { re: /\b(lighter|thinner)\b/, plan: "a lighter weight", label: "made it lighter", apply: (el) => (el.style.fontWeight = "300") },
    { re: /\b(italic|italics|italicise|italicize|slant)/, plan: "italics", label: "set it in italics", apply: (el) => (el.style.fontStyle = "italic") },
    { re: /\bunderline/, plan: "an underline", label: "underlined it", apply: (el) => el.classList.add("rev-underline") },
    { re: /\b(upper ?case|caps|capitals?)\b/, plan: "capitals", label: "set it in capitals", apply: (el) => { el.style.textTransform = "uppercase"; el.style.letterSpacing = "0.02em"; } },
    { re: /\b(round|rounded|rounder)\b/, plan: "rounded corners", label: "rounded its corners", apply: (el) => (el.style.borderRadius = "999px") },
    { re: /\bcent(er|re)(d|s)?\b/, plan: "centred text", label: "centred it", apply: (el) => (el.style.textAlign = "center") },
  ];

  function intentsFor(text) {
    const lower = text.toLowerCase();
    return INTENTS.filter((intent) => intent.re.test(lower));
  }

  // ---- The card: the extension's composer and card, built as card.js builds them ----

  const CLAUDE_MARK = "M 233.9 800.2 L 468.6 668.5 L 472.5 657.1 L 468.6 650.7 L 457.2 650.7 L 417.9 648.3 L 283.8 644.6 L 167.5 639.8 L 54.9 633.8 L 26.5 627.7 L 3.3e-05 592.7 L 2.7 575.2 L 26.5 559.2 L 60.7 562.2 L 136.1 567.3 L 249.4 575.1 L 331.5 580.0 L 453.2 592.6 L 472.5 592.6 L 475.3 584.8 L 468.7 580.0 L 463.5 575.1 L 346.3 495.7 L 219.5 411.8 L 153.1 363.5 L 117.1 339.0 L 99.0 316.1 L 91.2 266.0 L 123.8 230.0 L 167.6 233.0 L 178.8 236.0 L 223.2 270.2 L 318.0 343.5 L 441.8 434.7 L 459.9 449.7 L 467.1 444.6 L 468.0 441.0 L 459.9 427.4 L 392.6 305.7 L 320.7 181.9 L 288.8 130.6 L 280.3 99.8 C 277.3 87.2 275.1 76.5 275.1 63.6 L 312.3 13.2 L 332.8 6.6 L 382.3 13.2 L 403.2 31.3 L 434.0 101.7 L 483.8 212.5 L 561.1 363.2 L 583.8 407.9 L 595.8 449.3 L 600.4 461.9 L 608.2 461.9 L 608.2 454.7 L 614.5 369.8 L 626.3 265.6 L 637.7 131.5 L 641.7 93.7 L 660.4 48.4 L 697.5 24.0 L 726.5 37.8 L 750.3 72 L 747.0 94.0 L 732.8 186.2 L 705.1 330.5 L 686.9 427.1 L 697.5 427.1 L 709.6 415.0 L 758.4 350.1 L 840.6 247.4 L 876.8 206.7 L 919.1 161.7 L 946.3 140.2 L 997.6 140.2 L 1035.3 196.4 L 1018.4 254.4 L 965.6 321.4 L 921.8 378.2 L 859.0 462.7 L 819.7 530.4 L 823.4 535.8 L 832.7 534.9 L 974.6 504.7 L 1051.3 490.8 L 1142.8 475.1 L 1184.2 494.4 L 1188.7 514.1 L 1172.4 554.3 L 1074.6 578.4 L 959.8 601.4 L 788.9 641.8 L 786.8 643.4 L 789.2 646.3 L 866.2 653.6 L 899.1 655.4 L 979.8 655.4 L 1129.9 666.6 L 1169.1 692.5 L 1192.6 724.2 L 1188.7 748.4 L 1128.3 779.1 L 1046.8 759.8 L 856.5 714.6 L 791.3 698.3 L 782.3 698.3 L 782.3 703.7 L 836.6 756.8 L 936.3 846.8 L 1061.0 962.8 L 1067.4 991.4 L 1051.4 1014.1 L 1034.4 1011.7 L 924.8 929.2 L 882.6 892.1 L 786.8 811.4 L 780.4 811.4 L 780.4 819.9 L 802.5 852.2 L 919.0 1027.4 L 925.1 1081.1 L 916.6 1098.6 L 886.4 1109.1 L 853.2 1103.1 L 785.0 1007.3 L 714.6 899.5 L 657.9 802.8 L 650.9 806.8 L 617.4 1167.7 L 601.7 1186.1 L 565.5 1200 L 535.3 1177.0 L 519.3 1139.9 L 535.3 1066.5 L 554.6 970.7 L 570.3 894.6 L 584.5 800.1 L 592.9 768.7 L 592.4 766.6 L 585.5 767.5 L 514.2 865.3 L 405.8 1011.8 L 320.0 1103.6 L 299.5 1111.8 L 263.9 1093.3 L 267.2 1060.4 L 287.1 1031.1 L 405.8 880.1 L 477.4 786.5 L 523.6 732.4 L 523.3 724.6 L 520.5 724.6 L 205.2 929.3 L 149.1 936.6 L 124.9 914.0 L 127.9 876.8 L 139.4 864.8 L 234.2 799.5 L 233.8 799.8 Z";
  const ICONS = {
    withdraw: ["solid:M5.2 1.25h5.6l3.95 3.95v5.6l-3.95 3.95h-5.6L1.25 10.8V5.2Z", "knock:M5 8h6"],
    resolve: ["M2.75 8.5 6.25 12 13.25 4.5"],
    undo: ["M5.75 3.25 2.5 6.5l3.25 3.25", "M2.75 6.5h6.5a3.75 3.75 0 0 1 0 7.5H7.5"],
  };
  function svgOf(viewBox, paths, cls) {
    const svg = document.createElementNS(SVG, "svg");
    svg.setAttribute("viewBox", viewBox);
    svg.setAttribute("aria-hidden", "true");
    if (cls) svg.setAttribute("class", cls);
    for (const spec of paths) {
      // "solid:" fills a shape; "knock:" draws a line in the card's colour across it.
      const [, kind, d] = spec.match(/^(?:(solid|knock):)?(.*)$/);
      const path = document.createElementNS(SVG, "path");
      path.setAttribute("d", d);
      if (kind) path.setAttribute("class", kind);
      svg.append(path);
    }
    return svg;
  }
  const claudeMark = () => svgOf("0 0 1200 1200", [CLAUDE_MARK], "claude-mark");

  function h(tag, cls, ...children) {
    const node = document.createElement(tag);
    if (cls) node.className = cls;
    node.append(...children.filter((c) => c != null));
    return node;
  }
  function button(cls, label, onclick) {
    const b = h("button", cls, label);
    b.type = "button";
    b.addEventListener("click", onclick);
    return b;
  }
  function iconButton(cls, icon, label, onclick) {
    const b = button(`send icon ${cls}`, svgOf("0 0 16 16", ICONS[icon]), onclick);
    b.dataset.icon = icon;
    b.setAttribute("aria-label", label);
    return b;
  }
  function onEnter(field, fn) {
    field.addEventListener("keydown", (event) => {
      if (event.key === "Enter" && !event.shiftKey && !event.isComposing) {
        event.preventDefault();
        fn();
      }
    });
  }

  function openCardFor(tweak) {
    if (openCard && openCard.tweak !== tweak) closeCard({ cancel: true, keepFocus: true });
    if (openCard?.tweak === tweak) return;
    const panel = h("div", "panel");
    panel.setAttribute("role", "dialog");
    panel.setAttribute("aria-modal", "false");
    panel.tabIndex = -1;
    panel.setAttribute("aria-labelledby", "panel-title");
    root.append(panel);
    openCard = { tweak, panel, key: null };
    render(tweak);
    positionCard(tweak, { fit: true });
    (panel.querySelector("textarea") || panel).focus({ preventScroll: true });
  }

  // Beside what was picked when there's room, so it covers whole blocks, not
  // parts of lines; otherwise below it, above it, or to its left. Fixed, like
  // the real card, and kept in the viewport. Of those places it takes the one
  // that hides least of what the demo is showing: the picked element above
  // all, then the title block (the install commands the demo leads to), the
  // revision log (where the tweak's status ticks) and the headline (revision 1),
  // weighted in that order.
  const keepClear = [
    [".title-block", 3],
    [".revs-wrap", 2],
    ["[data-revision='1']", 1],
  ]
    .map(([selector, weight]) => ({ el: document.querySelector(selector), weight }))
    .filter(({ el }) => el);
  const overlap = (a, b) =>
    Math.max(0, Math.min(a.right, b.right) - Math.max(a.left, b.left)) *
    Math.max(0, Math.min(a.bottom, b.bottom) - Math.max(a.top, b.top));
  // Set while the page scrolls to make room below: the card is already where
  // the scroll will leave it, so scroll events mustn't move it meanwhile.
  let settling = false;

  function positionCard(tweak, { fit = false } = {}) {
    if (!openCard || openCard.tweak !== tweak || settling) return;
    const { panel } = openCard;
    const r = textRect(tweak.el);
    const w = panel.offsetWidth;
    const ph = panel.offsetHeight;
    const vw = document.documentElement.clientWidth;
    const box = (x, y) => ({ left: x, top: y, right: x + w, bottom: y + ph });
    const at = (x, y) => box(Math.min(Math.max(8, x), vw - w - 8), Math.min(Math.max(8, y), innerHeight - ph - 8));
    const places = [
      vw - r.right >= w + 56 ? at(r.right + 32, r.top - 12) : null,
      at(r.left, r.bottom + 24),
      at(r.left, r.top - ph - 40),
      r.left >= w + 56 ? at(r.left - w - 32, r.top - 12) : null,
    ].filter(Boolean);
    const others = keepClear
      .filter(({ el }) => !el.contains(tweak.el))
      .map(({ el, weight }) => ({ rect: el.getBoundingClientRect(), weight }));
    const cost = (p) => overlap(p, r) * 100 + others.reduce((sum, o) => sum + overlap(p, o.rect) * o.weight, 0);
    let spot = places.reduce((best, p) => (cost(p) < cost(best) ? p : best));

    // Nothing clear here, but there would be below it after a short scroll: make that scroll.
    const need = r.bottom + 24 + ph + 8 - innerHeight;
    const room = document.documentElement.scrollHeight - innerHeight - scrollY;
    const below = box(Math.min(Math.max(8, r.left), vw - w - 8), r.bottom + 24);
    if (fit && cost(spot) > 0 && need > 0 && need <= room && cost(below) === 0) {
      spot = box(below.left, below.top - need);
      settling = true;
      const settle = () => {
        if (!settling) return;
        settling = false;
        positionCard(tweak);
      };
      addEventListener("scrollend", settle, { once: true });
      setTimeout(settle, 900);
      scrollBy({ top: need, behavior: reduceMotion.matches ? "instant" : "smooth" });
    }
    panel.style.left = `${spot.left}px`;
    panel.style.top = `${spot.top}px`;
  }
  addEventListener(
    "scroll",
    () => {
      if (openCard) positionCard(openCard.tweak);
      placeOutline();
    },
    { passive: true },
  );

  function closeCard({ cancel = false, keepFocus = false } = {}) {
    if (!openCard) return;
    const { tweak, panel } = openCard;
    panel.remove();
    openCard = null;
    // A tweak that was never sent leaves nothing behind.
    if (cancel && tweak.state === "compose") {
      removeMarks(tweak);
      tweaks.delete(tweak.n);
      if (tweak.n === nextNumber - 1) nextNumber--;
      if (!keepFocus) tryIt.focus({ preventScroll: true });
      return;
    }
    if (!keepFocus) (tweak.delta || tryIt).focus({ preventScroll: true });
  }

  // The product's statuses (describe.js), and its tones.
  const STATUS = {
    sending: ["Sending…", "sent"],
    sent: ["Waiting for a session", "sent"],
    delivered: ["Claude Code has it", "sent"],
    replySent: ["Reply sent", "sent"],
    replyDelivered: ["Claude Code has your reply", "sent"],
    working: ["Claude Code is working on it", "working"],
    question: ["Claude Code has a question", "question"],
    done: ["Change saved", "done"],
    withdrawn: ["Withdrawn", "ended"],
  };
  // The statuses that say Claude has the tweak: the card shows Claude's spark for them, not the dot.
  const WITH_CLAUDE = new Set(["delivered", "replyDelivered", "working", "question"]);
  const OPEN = new Set(["sending", "sent", "delivered", "replySent", "replyDelivered", "working", "question"]);
  const LABELS = { plan: "Claude Code's plan", question: "Claude Code asks", reply: "You replied", summary: "Claude Code", notice: "Niptuck" };
  const FROM_CLAUDE = new Set(["plan", "question", "summary"]);

  function statusText(tweak) {
    const [text] = STATUS[tweak.state];
    return tweak.state === "working" ? `${text} · ${tweak.seconds} s` : text;
  }

  // The status line in the revision table, in the sheet's own style.
  function statusNode(tweak) {
    const [text, tone] = tweak.undone ? ["Undone", "ended"] : [statusText(tweak), STATUS[tweak.state][1]];
    const node = h("span", "status", text);
    node.dataset.tone = tone;
    return node;
  }

  function render(tweak) {
    if (openCard?.tweak === tweak) renderCard(tweak);
    renderRow(tweak);
  }

  // The card is rebuilt when what it holds changes; a new status only updates its status line.
  function renderCard(tweak) {
    const { panel } = openCard;
    const phase = tweak.state === "compose" ? "compose" : tweak.state === "question" ? "question" : tweak.state === "done" ? "done" : "open";
    const key = `${phase}|${tweak.log.length}|${Boolean(tweak.undone)}`;
    if (openCard.key !== key) {
      openCard.key = key;
      // A rebuild removes what had the focus (the field you sent from, the
      // button you pressed): keep it in the card, but only if it was there.
      const focused = root.activeElement;
      const hadFocus = focused === panel || panel.contains(focused);
      panel.replaceChildren(...(phase === "compose" ? composer(tweak) : card(tweak, phase)));
      positionCard(tweak, { fit: true });
      if (hadFocus) (panel.querySelector(".answer textarea") || panel).focus({ preventScroll: true });
    }
    const status = panel.querySelector(".status");
    if (status) {
      const tone = STATUS[tweak.state][1];
      status.className = `status tone-${tone}${tweak.state === "working" ? " working" : ""}${WITH_CLAUDE.has(tweak.state) ? " with-claude" : ""}`;
      status.querySelector(".status-text").textContent = statusText(tweak);
    }
  }

  function head(title, chip) {
    const t = h("span", "title", title);
    t.id = "panel-title";
    const close = button("close", "×", () => closeCard({ cancel: true }));
    close.setAttribute("aria-label", "Close");
    return h("div", "head", t, chip ? h("span", "chip", chip) : null, close);
  }

  function keyHint(...parts) {
    if (touch.matches) return null;
    return h("span", "hint", ...parts.flatMap(([key, words], i) => [i ? "  " : "", h("kbd", "", key), ` ${words}`]));
  }

  function composer(tweak) {
    const field = h("textarea");
    field.placeholder = "What should change?";
    field.rows = 3;
    field.setAttribute("aria-label", "Your tweak");
    field.value = tweak.draft || "";
    const send = button("send", "Send", () => sendFrom());
    const refresh = () => (send.disabled = !field.value.trim());
    const sendFrom = () => {
      if (!field.value.trim()) return;
      send.disabled = true;
      send.textContent = "Sending…";
      sendTweak(tweak, field.value);
    };
    field.addEventListener("input", () => {
      tweak.draft = field.value;
      refresh();
    });
    onEnter(field, sendFrom);
    refresh();
    return [
      head("New tweak", describe(tweak.el)),
      // Where the real composer says ⇧-click adds an element, the demo says what it can do.
      h("div", "pointed-at", h("p", "tip", "Simulated in this page. Try “make it orange”, “bigger” or “italic”.")),
      field,
      h("div", "foot", keyHint(["↵", "send"], ["⇧↵", "new line"], ["esc", "cancel"]), send),
    ];
  }

  function card(tweak, phase) {
    const status = h("div", "status", h("span", "dot"), claudeMark(), h("span", "status-text"));
    status.setAttribute("aria-live", "polite");
    const thread = h(
      "div",
      "thread",
      ...tweak.log.map((entry) =>
        h(
          "div",
          `entry kind-${entry.kind}${FROM_CLAUDE.has(entry.kind) ? " from-claude" : ""}`,
          h("div", "entry-label", FROM_CLAUDE.has(entry.kind) ? claudeMark() : null, LABELS[entry.kind]),
          h("p", "entry-text", entry.text),
        ),
      ),
    );
    thread.tabIndex = 0;
    thread.setAttribute("role", "region");
    thread.setAttribute("aria-label", "Conversation");
    const parts = [head(`Tweak ${tweak.n}`), status, h("p", "request", tweak.request), thread];

    if (tweak.undone) parts.push(h("div", "undo undo-undone", h("p", "undo-note", "Undone")));

    if (phase === "question") {
      const reply = h("textarea");
      reply.placeholder = "Your answer…";
      reply.rows = 2;
      reply.setAttribute("aria-label", "Your answer to the question");
      const send = button("send", "Reply", () => answer(tweak, reply.value));
      send.disabled = true;
      reply.addEventListener("input", () => (send.disabled = !reply.value.trim()));
      onEnter(reply, () => answer(tweak, reply.value));
      parts.push(h("div", "answer", reply, h("div", "foot", keyHint(["↵", "reply"], ["⇧↵", "new line"]), send)));
    }

    const actions = h("div", "actions", h("span", "error"));
    if (phase === "done") {
      if (tweak.changes && !tweak.undone) actions.append(iconButton("secondary undo-button", "undo", "Undo", () => undo(tweak)));
      actions.append(iconButton("finish secondary", "resolve", "Resolve", () => resolve(tweak)));
    } else if (OPEN.has(tweak.state)) {
      actions.append(iconButton("finish quiet", "withdraw", "Stop and withdraw", () => withdraw(tweak)));
    }
    parts.push(actions);
    return parts;
  }

  // The wide sheet (landing.css stacks the hero at 1080 px) puts the log above the headline.
  const revsWrap = revsBody.closest(".revs-wrap");
  const revsWide = matchMedia("(min-width: 1081px)");
  revsWide.addEventListener("change", () => {
    if (!revsWrap) return;
    revsWrap.style.height = "";
    // Back on the wide sheet with several revisions: show one row again, the newest.
    if (revsWide.matches && revsBody.rows.length > 1) {
      const head = revsWrap.scrollHeight - [...revsBody.rows].reduce((sum, r) => sum + r.offsetHeight, 0);
      revsWrap.style.height = `${head + revsBody.rows[revsBody.rows.length - 1].offsetHeight + 2}px`;
      revsWrap.scrollTop = revsWrap.scrollHeight;
    }
  });

  // The closing title block counts the revisions made on this sheet: the
  // headline's, and every tweak sent and not withdrawn.
  const revisionCounts = document.querySelectorAll("[data-revision-count]");
  function countRevisions() {
    const n = [...tweaks.values()].filter((t) => t.n === 1 || (t.state && t.state !== "compose" && t.state !== "withdrawn")).length;
    for (const node of revisionCounts) node.textContent = String(n);
  }

  function renderRow(tweak) {
    if (tweak.state === "compose") return;
    countRevisions();
    let row = revsBody.querySelector(`tr[data-rev="${tweak.n}"]`);
    if (!row) {
      // Where the log sits above the headline, it keeps the height it has and
      // scrolls to the new revision, so the headline never moves. Stacked
      // below everything else, it just grows.
      const wrap = revsWide.matches ? revsWrap : null;
      if (wrap && !wrap.style.height) wrap.style.height = `${wrap.offsetHeight}px`;
      row = h("tr", "", h("td", "", String(tweak.n)), h("td"), h("td"));
      row.dataset.rev = tweak.n;
      revsBody.append(row);
      wrap?.scrollTo({ top: wrap.scrollHeight, behavior: reduceMotion.matches ? "auto" : "smooth" });
      row.dataset.fresh = "";
      setTimeout(() => delete row.dataset.fresh, 1400);
    }
    // As on a drawing, the row describes the revision: the request while it's
    // open, then what was changed (an answer may have changed it). One line a
    // row: the cell cuts a long description short, and its title holds it all.
    const description = tweak.description ?? tweak.request;
    row.children[1].textContent = description;
    row.children[1].title = description;
    row.children[2].replaceChildren(statusNode(tweak));
  }

  // ---- The simulated round trip ----

  const wait = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

  async function step(tweak, state, ms) {
    if (tweak.stopped) return false;
    tweak.state = state;
    render(tweak);
    await wait(ms);
    return !tweak.stopped;
  }

  async function sendTweak(tweak, text) {
    const request = text.trim();
    if (!request) return;
    tweak.request = request;
    if (!(await step(tweak, "sending", 350))) return;
    if (!(await step(tweak, "sent", 900))) return;
    if (!(await step(tweak, "delivered", 900))) return;
    await work(tweak, request);
  }

  async function answer(tweak, text) {
    const reply = text.trim();
    if (!reply) return;
    tweak.log.push({ kind: "reply", text: reply });
    if (!(await step(tweak, "replySent", 600))) return;
    if (!(await step(tweak, "replyDelivered", 800))) return;
    await work(tweak, reply);
  }

  async function work(tweak, text) {
    const intents = intentsFor(text);
    if (!intents.length) {
      tweak.log.push({
        kind: "question",
        text: "In this simulation I can change its colour, size, weight, slant, underline, case, corners or alignment. Which would you like?",
      });
      tweak.state = "question";
      render(tweak);
      return;
    }
    tweak.log.push({ kind: "plan", text: `I'll give it ${intents.map((i) => i.plan).join(" and ")}.` });
    for (let s = 1; s <= 3; s++) {
      tweak.seconds = s;
      if (!(await step(tweak, "working", 1000))) return;
    }
    const before = { style: tweak.el.getAttribute("style"), className: tweak.el.className };
    const computed = getComputedStyle(tweak.el);
    for (const intent of intents) intent.apply(tweak.el, computed);
    tweak.changes = before;
    const summary = intents.map((i) => i.label).join(", and ");
    tweak.description = `${summary[0].toUpperCase()}${summary.slice(1)}`;
    tweak.log.push({ kind: "summary", text: `${tweak.description}.` });
    tweak.state = "done";
    render(tweak);
    placeAll();
  }

  function withdraw(tweak) {
    tweak.stopped = true;
    tweak.state = "withdrawn";
    renderRow(tweak);
    removeMarks(tweak);
    tweak.resolved = true;
    closeCard({ keepFocus: true });
    tryIt.focus({ preventScroll: true });
  }

  function undo(tweak) {
    const { style, className } = tweak.changes;
    if (style === null) tweak.el.removeAttribute("style");
    else tweak.el.setAttribute("style", style);
    tweak.el.className = className;
    tweak.undone = true;
    render(tweak);
    placeAll();
  }

  function resolve(tweak) {
    tweak.resolved = true;
    removeMarks(tweak);
    closeCard({ keepFocus: true });
    tryIt.focus({ preventScroll: true });
  }
})();
