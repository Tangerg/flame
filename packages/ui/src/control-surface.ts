import * as stylex from "@stylexjs/stylex";
import { color, edge, layout, radius, space, surface } from "./tokens.stylex";

export const MENU_SURFACE = stylex.create({
  content: { padding: layout.menuInset, scrollPaddingBlock: layout.menuInset },
  // HeroUI's list-box item geometry. A selected option keeps Flame's accent wash, since these
  // rows carry no checkmark indicator.
  item: {
    minHeight:
      "max(var(--menu-item-height, var(--menu-row-height, 2.25rem)), var(--control-target-min))",
    gap: space.s3,
    borderRadius: radius.menu,
    borderWidth: 0,
    paddingInline: space.s2,
    paddingBlock: space.s1_5,
    color: color.foreground,
    cursor: "var(--cursor-interactive)",
    textAlign: "start",
    overflowWrap: "anywhere",
    // Base UI moves the highlight with the pointer; a separate :hover fill would light a
    // second row under a resting cursor while the keyboard moves the highlight elsewhere.
    backgroundColor: {
      default: "transparent",
      ":is([data-highlighted]):not(:disabled, [aria-disabled=true], [data-disabled])":
        surface.default,
      ':is([aria-selected="true"])': surface.selected,
      ':is([aria-selected="true"]):is([data-highlighted]):not(:disabled, [aria-disabled=true], [data-disabled])':
        surface.selectedHover,
    },
    opacity: {
      default: 1,
      ':is(:disabled, [aria-disabled="true"], [data-disabled])':
        "var(--disabled-opacity)",
    },
    transitionProperty: "background-color",
    transitionDuration: "150ms",
    transitionTimingFunction: "var(--ease-smooth)",
  },
});

/**
 * HeroUI's card: its radius and surface shadow on the host's card plane, without an edge.
 */
export const CARD_SURFACE = stylex.create({
  face: {
    // In the dark a card has the shade that sets code apart from the page.
    "--source-face": "color-mix(in oklab, var(--foreground) 6%, transparent)",
    borderRadius: radius.card,
    backgroundColor: surface.card,
    boxShadow: "var(--surface-shadow)",
  },
});

export const CHOICE_SURFACE = stylex.create({
  mark: {
    display: "grid",
    height: "var(--control-mark-size)",
    width: "var(--control-mark-size)",
    flexShrink: 0,
    placeItems: "center",
    borderWidth: edge.control,
    borderStyle: "solid",
    borderColor: surface.controlEdge,
    backgroundColor: surface.canvas,
    lineHeight: 1,
    color: color.muted,
  },
  square: { borderRadius: radius.mark },
  selected: {
    borderColor: color.accent,
    backgroundColor: color.accent,
    color: color.accentForeground,
  },
});
