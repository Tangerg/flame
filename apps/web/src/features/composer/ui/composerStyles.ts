import * as stylex from "@stylexjs/stylex";
import { color, fontSize, leading, space, surface, weight } from "@flame/ui/tokens.stylex";

export const composerStyles = stylex.create({
  surface: { maxHeight: "var(--composer-surface-limit, none)" },
  editorInset: {
    "--draft-travel": "min(var(--composer-editor-top), var(--composer-editor-bottom))",
    display: "flex",
    cursor: "text",
    minHeight: 0,
    flexDirection: "column",
    overflowY: "auto",
    overscrollBehavior: "contain",
    scrollPaddingBlock: space.s0_5,
    paddingBlockStart: "var(--composer-editor-top)",
    paddingBlockEnd: "var(--composer-editor-bottom)",
    paddingInlineStart: "var(--composer-editor-start)",
    paddingInlineEnd: "var(--composer-editor-end)",
  },
  // A growing draft would run into what is attached above it.
  editorBelowTray: { "--draft-travel": "0px" },
  editor: { minHeight: "1.5lh", maxHeight: "6lh" },
  cornerAction: {
    "--button-radius": "var(--shape-pill)",
  },
  warning: {
    flexShrink: 0,
    paddingInlineStart: "var(--composer-editor-start)",
    paddingInlineEnd: "var(--composer-editor-end)",
    paddingBottom: { default: 0, ":not(:empty)": space.s2 },
    color: color.muted,
    fontSize: fontSize.uiSm,
    lineHeight: leading.body,
  },
  dropCue: {
    position: "absolute",
    inset: 0,
    zIndex: 1,
    display: "flex",
    alignItems: "center",
    justifyContent: "center",
    gap: space.s2,
    paddingInline: "var(--composer-editor-start)",
    borderRadius: "inherit",
    backgroundColor: surface.default,
    color: color.accentSoftForeground,
    pointerEvents: "none",
  },
  dropCueRefused: { color: color.warningSoftForeground },
  dropLabel: { color: color.foreground, fontWeight: weight.medium, overflowWrap: "anywhere" },
});
