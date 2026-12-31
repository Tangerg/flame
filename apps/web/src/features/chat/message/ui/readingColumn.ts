import * as stylex from "@stylexjs/stylex";
import { draft } from "@flame/ui/tokens.stylex";
import { readingGutter } from "@/ui/agent/shell.stylex";

// Forty-five Han characters at the reading size, between the wide margins.
const WIDTH = "calc(736px + 2 * 24px)";

export const readingColumn = stylex.create({
  /** Where the conversation scrolls. Its messages start in line with the text of the draft. */
  viewport: {
    // Rows are centred in the width that scrolls (100%), not in that of the frame (100cqi).
    "--transcript-text-shift": `calc(${draft.textStart} - (min(100cqi, ${WIDTH}) - min(100%, ${WIDTH})) / 2)`,
    scrollbarGutter: "stable both-edges",
    overscrollBehavior: "contain",
  },
  box: { marginInline: "auto", width: "100%", maxWidth: WIDTH },
  gutter: {
    "--reading-column-inset": {
      default: readingGutter.narrow,
      "@container conversation (min-width: 640px)": readingGutter.wide,
    },
    paddingInlineStart: "var(--reading-column-inset)",
    paddingInlineEnd: "var(--reading-column-inset)",
  },
  messageTextStart: {
    paddingInlineStart: "calc(var(--reading-column-inset) + var(--transcript-text-shift, 0px))",
  },
});
