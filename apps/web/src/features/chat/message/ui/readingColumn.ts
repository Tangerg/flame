import * as stylex from "@stylexjs/stylex";
import { draft } from "@flame/ui/tokens.stylex";
import { readingGutter } from "@/ui/agent/shell.stylex";

// Forty-five Han characters at the reading size, between the wide margins.
const WIDTH = "calc(736px + 2 * 24px)";

export const readingColumn = stylex.create({
  /** Where the conversation scrolls. Its messages start in line with the text of the draft. */
  viewport: {
    "--transcript-text-shift": draft.textStart,
    scrollbarGutter: "stable both-edges",
    overscrollBehavior: "contain",
  },
  box: { marginInline: "auto", width: "100%", maxWidth: WIDTH },
  gutter: { paddingInlineStart: readingGutter.inline, paddingInlineEnd: readingGutter.inline },
  messageTextStart: {
    paddingInlineStart: `calc(${readingGutter.inline} + var(--transcript-text-shift, 0px))`,
  },
});
