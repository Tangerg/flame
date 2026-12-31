import * as stylex from "@stylexjs/stylex";
import { raised } from "./control-surface.stylex";
import { color, edge, radius, room, surface } from "./tokens.stylex";

// In the dark a plane has the shade that sets source apart from the page.
const SOURCE_FILL = "color-mix(in oklab, var(--foreground) 6%, var(--surface))";

/** A plane of its own on the page, without an edge. */
export const CARD_SURFACE = stylex.create({
  face: {
    [room.ground]: surface.card,
    [room.sourceFill]: SOURCE_FILL,
    borderRadius: radius.card,
    backgroundColor: surface.card,
    boxShadow: "var(--surface-shadow)",
  },
});

/** What opens over the page. */
export const OVERLAY_SURFACE = stylex.create({
  face: {
    "@layer components": {
      [room.ground]: surface.overlay,
      [room.sourceFill]: SOURCE_FILL,
      backgroundColor: surface.overlay,
      boxShadow: "var(--overlay-shadow)",
    },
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
    boxShadow: room.barShadow,
  },
});

/** The dark field that pictures are looked at on, in either theme. */
export const MEDIA_SURFACE = stylex.create({
  field: {
    color: color.onMedia,
    [room.ground]: surface.mediaField,
    backgroundColor: surface.mediaField,
    [room.ghostInk]: color.onMedia,
    [room.ghostFill]: `color-mix(in srgb, ${color.onMedia} 12%, transparent)`,
  },
});

/** The composer, and what it holds up for an answer: an edge and a deeper shadow. */
export const RAISED_SURFACE = stylex.create({
  face: {
    [room.ground]: "var(--field-background)",
    [room.sourceFill]: SOURCE_FILL,
    borderRadius: radius.composer,
    backgroundColor: "var(--field-background)",
    boxShadow: `0 0 0 0.5px ${raised.edge}, 0 3px 8px ${raised.shadow}, 0 0 20px color-mix(in oklab, var(--shadow-cast) 22%, transparent)`,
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
