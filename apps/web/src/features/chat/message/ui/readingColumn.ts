import * as stylex from "@stylexjs/stylex";
import { draft, surface } from "@flame/ui/tokens.stylex";

export const readingColumn = stylex.create({
  /** Where the conversation scrolls. Its messages start in line with the text of the draft. */
  viewport: {
    // Rows are centred in the width that scrolls (100%), not in that of the frame (100cqi).
    "--transcript-text-shift": `calc(${draft.textStart} - (min(100cqi, var(--reading-column-max)) - min(100%, var(--reading-column-max))) / 2)`,
    scrollbarGutter: "stable both-edges",
    overscrollBehavior: "contain",
    backgroundColor: surface.canvas,
    backgroundImage: { default: null, ":is([data-paper-texture] *)": surface.texture },
  },
  box: { marginInline: "auto", width: "100%", maxWidth: "var(--reading-column-max)" },
  gutter: {
    "--reading-column-inset": {
      default: "var(--reading-gutter)",
      "@container conversation (min-width: 640px)": "var(--reading-gutter-wide)",
    },
    paddingInlineStart: "var(--reading-column-inset)",
    paddingInlineEnd: "var(--reading-column-inset)",
  },
  messageTextStart: {
    paddingInlineStart: "calc(var(--reading-column-inset) + var(--transcript-text-shift, 0px))",
  },
});
