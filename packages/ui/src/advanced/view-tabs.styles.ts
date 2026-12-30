import * as stylex from "@stylexjs/stylex";
import {
  color,
  font,
  fontSize,
  layout,
  motion,
  radius,
  space,
  surface,
  weight,
} from "../tokens.stylex";

const height = "var(--control-height-sm)";
const inset = space.s2;
const corner = `min(${radius.row}, calc(${height} / 2))`;
const actionInset = `calc((${height} - var(--control-height-xs)) / 2)`;

export const tabStyles = stylex.create({
  tab: {
    "--tab-measure": "6",
    "--tab-pin": "0px",
    position: "relative",
    display: "flex",
    height,
    // Long names give way before the strip scrolls. A short name keeps its own width.
    flexBasis: `min(100%, 2 * ${inset} + var(--icon-sm) + ${space.s1} + var(--tab-measure) * ${fontSize.uiSm} + var(--tab-pin))`,
    flexGrow: 1,
    flexShrink: 0,
    minWidth: 0,
    maxWidth: "max-content",
    alignItems: "center",
    borderRadius: corner,
    outline: { ":has(> [role=tab]:focus-visible)": "var(--focus-ring)" },
    outlineOffset: "var(--focus-inset-offset)",
    color: {
      default: color.muted,
      "@media (hover: hover)": { ":hover": color.foreground },
      ":focus-within": color.foreground,
      ":is([data-active])": color.foreground,
    },
    backgroundColor: {
      default: null,
      "@media (hover: hover)": {
        ":not([data-active], [data-dragging]):hover": surface.hover,
      },
      ":is([data-dragging])": surface.overlay,
    },
    boxShadow: { ":is([data-dragging])": "var(--surface-shadow)" },
    transitionProperty: {
      default: "background-color, color",
      ":is([data-dragging])": "none",
    },
    transitionDuration: motion.color,
    transitionTimingFunction: motion.easeState,
  },
  fileTab: { "--tab-measure": "8" },
  qualifiedTab: { "--tab-measure": "10" },
  pinnedTab: { "--tab-pin": `calc(var(--icon-xs) + ${space.s1})` },
  tabIcon: {
    "@media (hover: hover)": {
      opacity: "calc(1 - var(--reveal-pointer))",
      transitionProperty: "opacity",
      transitionDuration: motion.color,
      transitionTimingFunction: motion.easeState,
      visibility: {
        default: null,
        ":is([data-view-tab]:has([data-view-tab-grip]:focus) *)": "hidden",
      },
    },
  },
  indicator: { backgroundColor: surface.navCurrent },
  label: {
    display: "inline-flex",
    height: "100%",
    minWidth: 0,
    maxWidth: "16em",
    alignItems: "center",
    gap: space.s1,
    borderRadius: "inherit",
    paddingInlineStart: inset,
    paddingInlineEnd: { default: 0, "@media (hover: hover)": inset },
    fontWeight: weight.medium,
    color: "inherit",
  },
  qualifiedFile: { maxWidth: "20em" },
  // On same-name files the directory is the only part that tells the tabs apart.
  fileDirectory: {
    flexShrink: 0,
    maxWidth: "42%",
    color: color.muted,
    fontWeight: weight.regular,
  },
  tabAction: {
    "--button-size": layout.controlHeightXs,
    borderRadius: `max(0px, calc(${corner} - ${actionInset}))`,
  },
  // The keyboard grip uses the close button's slot so selection never resizes a tab.
  sortHandle: {
    position: "absolute",
    insetBlockStart: actionInset,
    insetInlineStart: {
      default: "auto",
      "@media (hover: hover)": actionInset,
    },
    insetInlineEnd: {
      default: actionInset,
      "@media (hover: hover)": "auto",
    },
    cursor: "grab",
    outlineOffset: "var(--focus-inset-offset)",
    opacity: { default: 0, ":focus": 1 },
    pointerEvents: { default: "none", ":focus": "auto" },
  },
  tabClose: {
    "--reveal-visibility": {
      default: null,
      ":is([data-view-tab-grip]:focus ~ *)": "hidden",
    },
    "@media (hover: hover)": {
      pointerEvents: {
        default: null,
        ":is([data-view-tab]:not(:hover) *)": "none",
      },
      transition:
        "opacity var(--dur-color) var(--ease-state), visibility var(--dur-color), background-color var(--dur-fast) var(--ease-out), transform var(--dur-fast) var(--ease-out)",
    },
    position: { default: null, "@media (hover: hover)": "absolute" },
    insetInlineStart: {
      default: null,
      "@media (hover: hover)": actionInset,
    },
    marginInlineEnd: { default: actionInset, "@media (hover: hover)": 0 },
    "--button-fg": color.muted,
  },
  badge: {
    flexShrink: 0,
    fontFamily: font.mono,
    lineHeight: 1,
    color: color.foregroundFaint,
  },
  list: {
    position: "relative",
    userSelect: "none",
    display: "flex",
    alignItems: "center",
    gap: space.s0_5,
    width: "100%",
    isolation: "isolate",
  },
});
