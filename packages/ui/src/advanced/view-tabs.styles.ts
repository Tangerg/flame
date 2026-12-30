import * as stylex from "@stylexjs/stylex";
import { color, font, motion, space, surface, weight } from "../tokens.stylex";

export const tabStyles = stylex.create({
  tab: {
    "--tab-height": "var(--dock-tab-height, 1.75rem)",
    "--tab-radius": "var(--dock-tab-radius, var(--radius))",
    "--tab-inset": "var(--dock-tab-inset, 0.5rem)",
    "--tab-action-inset":
      "calc((var(--tab-height) - var(--control-height-xs, 1.5rem)) / 2)",
    "--tab-measure": "6",
    "--tab-pin": "0px",
    position: "relative",
    display: "flex",
    height: "var(--tab-height)",
    // Long names give way before the strip scrolls. A short name keeps its own width.
    flexBasis:
      "min(100%, var(--tab-inset) * 2 + var(--icon-sm, 1rem) + var(--spacing) + var(--tab-measure) * var(--fs-ui-sm, 0.875rem) + var(--tab-pin))",
    flexGrow: 1,
    flexShrink: 0,
    minWidth: 0,
    maxWidth: "max-content",
    alignItems: "center",
    borderRadius: "var(--tab-radius)",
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
      ":is([data-dragging])": surface.floating,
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
  pinnedTab: { "--tab-pin": "calc(var(--icon-xs, 0.75rem) + var(--spacing))" },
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
  indicator: {
    "@media (forced-colors: active)": {
      outline: "2px solid Highlight",
      outlineOffset: "-2px",
    },
    position: "absolute",
    insetInlineStart: 0,
    top: 0,
    width: "100%",
    height: "100%",
    borderRadius: "inherit",
    backgroundColor: "var(--dock-tab-active-surface, var(--default))",
    zIndex: -1,
    pointerEvents: "none",
    transitionProperty: "translate, width",
    transitionDuration: motion.med,
    transitionTimingFunction: motion.easeOut,
  },
  label: {
    display: "inline-flex",
    height: "100%",
    minWidth: 0,
    maxWidth: "16em",
    alignItems: "center",
    gap: space.s1,
    borderRadius: "inherit",
    borderWidth: 0,
    backgroundColor: "transparent",
    paddingBlock: 0,
    paddingInlineStart: "var(--tab-inset)",
    paddingInlineEnd: {
      default: 0,
      "@media (hover: hover)": "var(--tab-inset)",
    },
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
    "--control-height-sm": "var(--control-height-xs, 1.5rem)",
    flexShrink: 0,
    borderRadius: "max(0px, calc(var(--tab-radius) - var(--tab-action-inset)))",
    "corner-shape": "inherit",
  },
  // The keyboard grip uses the close button's slot so selection never resizes a tab.
  sortHandle: {
    position: "absolute",
    insetBlockStart: "var(--tab-action-inset)",
    insetInlineStart: {
      default: "auto",
      "@media (hover: hover)": "var(--tab-action-inset)",
    },
    insetInlineEnd: {
      default: "var(--tab-action-inset)",
      "@media (hover: hover)": "auto",
    },
    cursor: "grab",
    boxShadow: { ":focus-visible": "none" },
    outline: { ":focus-visible": "var(--focus-ring)" },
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
        "opacity var(--dur-color) var(--ease-state), visibility var(--dur-color), background-color var(--polish-fast), transform var(--polish-fast)",
    },
    position: { default: null, "@media (hover: hover)": "absolute" },
    insetInlineStart: {
      default: null,
      "@media (hover: hover)": "var(--tab-action-inset)",
    },
    marginInlineEnd: {
      default: "var(--tab-action-inset)",
      "@media (hover: hover)": 0,
    },
    color: color.muted,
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
