import * as stylex from "@stylexjs/stylex";
import { color, edge, radius, surface } from "./tokens.stylex";

/** A plane of its own on the page, without an edge. */
export const CARD_SURFACE = stylex.create({
  face: {
    // In the dark a card has the shade that sets code apart from the page.
    "--source-face": "color-mix(in oklab, var(--foreground) 6%, transparent)",
    borderRadius: radius.card,
    backgroundColor: surface.card,
    boxShadow: "var(--surface-shadow)",
  },
});

/** A bar that floats over what it acts on. */
export const FLOATING_SURFACE = stylex.create({
  face: {
    position: "relative",
    isolation: "isolate",
    overflow: "hidden",
    color: color.foreground,
    backgroundColor: surface.overlay,
    boxShadow: "var(--overlay-shadow)",
  },
});

/** The composer, and what it holds up for an answer: an edge and a deeper shadow. */
export const RAISED_SURFACE = stylex.create({
  face: {
    "--raised-edge": "color-mix(in oklab, var(--foreground) 12%, transparent)",
    "--raised-depth":
      "color-mix(in oklab, var(--shadow-cast) 20%, transparent)",
    borderRadius: radius.composer,
    backgroundColor: "var(--field-background)",
    boxShadow:
      "0 0 0 0.5px var(--raised-edge), 0 3px 8px var(--raised-depth), 0 0 20px color-mix(in oklab, var(--shadow-cast) 22%, transparent)",
    outline: {
      default: null,
      "@media (forced-colors: active)": "1px solid CanvasText",
    },
  },
});

export const CHOICE_SURFACE = stylex.create({
  mark: {
    display: "grid",
    height: "1.125rem",
    width: "1.125rem",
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
