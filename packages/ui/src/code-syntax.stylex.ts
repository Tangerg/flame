import * as stylex from "@stylexjs/stylex";

const accent =
  "color-mix(in oklab, var(--accent-soft-foreground) 90%, var(--foreground))";

/** The ink of each kind of code. The rest is written in the ink of the text. */
export const codeInk = stylex.defineConsts({
  comment: "var(--muted)",
  keyword: accent,
  string: "var(--success-soft-foreground)",
  parameter: "var(--foreground-soft)",
  // The accent's complement at the same lightness, so a custom accent keeps both inks apart.
  function:
    "color-mix(in oklab, oklch(from var(--accent-soft-foreground) l calc(c * 0.8) calc(h + 195)) 82%, var(--foreground))",
  link: accent,
  inserted: "var(--success-soft-foreground)",
  deleted: "var(--danger-soft-foreground)",
});
