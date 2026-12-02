// Shared behaviour: copy buttons, the docs contents toggle, and the docs scroll-spy.

// ---- Copy buttons: <button command="--copy" commandfor="id"> with a role="status" bubble after it ----

const timers = new WeakMap();
let lastMessage = "";

function report(button, ok) {
  const tip = button.nextElementSibling;
  clearTimeout(timers.get(button));
  button.removeAttribute("data-copied");
  button.removeAttribute("data-failed");
  let message = ok ? "Copied" : "Copy failed";
  // VoiceOver skips a message identical to the last one from the same region.
  if (message === lastMessage) message += " ";
  lastMessage = message;
  tip.textContent = "";
  void button.offsetWidth;
  button.setAttribute(ok ? "data-copied" : "data-failed", "");
  requestAnimationFrame(() => (tip.textContent = message));
  timers.set(
    button,
    setTimeout(() => {
      button.removeAttribute("data-copied");
      button.removeAttribute("data-failed");
      tip.textContent = "";
    }, 2000),
  );
}

async function copy(button, target) {
  const text = target.innerText.trim();
  if (!text) return;
  try {
    await navigator.clipboard.writeText(text);
    report(button, true);
  } catch {
    report(button, false);
  }
}

if ("CommandEvent" in window) {
  // command events don't bubble: listen in the capture phase.
  document.addEventListener(
    "command",
    (event) => {
      if (event.command === "--copy") copy(event.source, event.target);
    },
    true,
  );
} else {
  document.addEventListener("click", (event) => {
    if (event.defaultPrevented) return;
    const button = event.target.closest('button[command="--copy"]');
    if (!button) return;
    const target = document.getElementById(button.getAttribute("commandfor"));
    if (target) copy(button, target);
  });
}

// ---- Docs: the contents toggle on narrow sheets ----

const toggle = document.querySelector(".index-toggle");
if (toggle) {
  const list = document.getElementById(toggle.getAttribute("aria-controls"));
  toggle.addEventListener("click", () => {
    const open = toggle.getAttribute("aria-expanded") !== "true";
    toggle.setAttribute("aria-expanded", String(open));
    list.toggleAttribute("data-open", open);
  });
  list.addEventListener("click", (event) => {
    if (event.target.closest("a") && toggle.offsetParent !== null) {
      toggle.setAttribute("aria-expanded", "false");
      list.removeAttribute("data-open");
    }
  });
}

// ---- Docs: highlight the section in view in the page's contents ----

const spy = document.querySelector(".page-sections");
if (spy) {
  const links = [...spy.querySelectorAll("a")];
  // The current section is a location within the page; the others carry no aria-current.
  const mark = (current) => {
    for (const link of links) {
      if (link === current) link.setAttribute("aria-current", "location");
      else link.removeAttribute("aria-current");
    }
  };
  if (CSS.supports("scroll-target-group: auto")) {
    // :target-current updates as the page scrolls: read it once a frame.
    let queued = false;
    const sync = () => {
      queued = false;
      mark(spy.querySelector("a:target-current"));
    };
    const queue = () => {
      if (!queued) (queued = true), requestAnimationFrame(sync);
    };
    queue();
    addEventListener("scroll", queue, { passive: true });
  } else {
    const byId = new Map(links.map((link) => [link.hash.slice(1), link]));
    const observer = new IntersectionObserver(
      (entries) => {
        for (const entry of entries) {
          if (!entry.isIntersecting) continue;
          const active = byId.get(entry.target.id);
          for (const link of links) link.classList.toggle("target-current", link === active);
          mark(active);
        }
      },
      { rootMargin: "-20% 0px -70% 0px", threshold: 0 },
    );
    for (const id of byId.keys()) {
      const section = document.getElementById(id);
      if (section) observer.observe(section);
    }
  }
}
