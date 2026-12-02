// The toolbar icon for each colour scheme (design.md § Toolbar button). The
// manifest's default_icon is the light set; the worker swaps in the dark set
// while the browser is in dark mode, which a PNG can't follow on its own.
export const TOOLBAR_ICONS = {
  light: { 16: "icons/icon-16.png", 32: "icons/icon-32.png" },
  dark: { 16: "icons/icon-16-dark.png", 32: "icons/icon-32-dark.png" },
};
