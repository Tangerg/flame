import * as stylex from "@stylexjs/stylex";

// A button inside a row keeps the same inset on every side and a corner concentric with the
// row's. Its focus ring hugs the button because lists clip whatever leaves the row.
export const rowControl = stylex.create({
  slot: {
    "--control-height-sm": "var(--control-height-xs)",
    "--button-radius": "calc(var(--row-radius) - var(--spacing))",
    "--ring-offset-width": "0px",
  },
});
