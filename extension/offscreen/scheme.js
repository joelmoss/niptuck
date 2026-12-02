// Tells the worker the browser's colour scheme now and whenever it changes,
// so the toolbar icon can follow it (lib/icons.js).
//
// This document never renders, and Chrome fires a media query's change event
// while rendering, so the event can't be relied on here. matches is read fresh
// each time, so it is checked once a second, and the worker hears only of a
// change.
const dark = matchMedia("(prefers-color-scheme: dark)");
let told;
function tell() {
  if (dark.matches === told) return;
  told = dark.matches;
  chrome.runtime.sendMessage({ type: "color-scheme", dark: told }).catch(() => {
    told = undefined; // the worker missed it: say it again next time
  });
}
dark.addEventListener("change", tell);
setInterval(tell, 1000);
tell();
