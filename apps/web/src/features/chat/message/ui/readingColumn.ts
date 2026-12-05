import * as stylex from "@stylexjs/stylex";

export const readingColumn = stylex.create({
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
