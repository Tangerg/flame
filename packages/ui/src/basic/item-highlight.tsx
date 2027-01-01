import * as stylex from "@stylexjs/stylex";
import { motion as anim } from "motion/react";
import { createContext, use, useId, useState, type ReactNode } from "react";
import { themeTransition } from "../theme-motion";
import { segmentStyles } from "./segment.styles";
import { radius, surface } from "../tokens.stylex";

interface HoverTrack {
  layoutId: string;
  hovered: string | null;
  enter: (key: string) => void;
}

const Ctx = createContext<HoverTrack | null>(null);

const styles = stylex.create({
  track: { display: "contents" },
  highlight: {
    position: "absolute",
    pointerEvents: "none",
    inset: 0,
    zIndex: -1,
  },
  hover: { borderRadius: radius.row, backgroundColor: surface.hover },
  chosen: {
    borderRadius: radius.row,
    backgroundColor: surface.default,
    // Forced colors drop the fill, and draw this outline instead.
    outline: "2px solid transparent",
    outlineOffset: -2,
  },
});

const LOOKS = {
  hover: styles.hover,
  chosen: styles.chosen,
  thumb: segmentStyles.thumb,
};

/** Has one highlight follow the pointer over the rows in it, without a box. */
export function HoverTrack({ children }: { children: ReactNode }) {
  const layoutId = useId();
  const [hovered, setHovered] = useState<string | null>(null);
  const track: HoverTrack = { layoutId, hovered, enter: setHovered };
  return (
    <Ctx value={track}>
      <div
        data-slot="hover-track"
        {...stylex.props(styles.track)}
        onPointerLeave={() => setHovered(null)}
      >
        {children}
      </div>
    </Ctx>
  );
}

/** The track that an element stands in. */
export function closestHoverTrack(element: Element): HTMLElement | null {
  return element.closest<HTMLElement>('[data-slot="hover-track"]');
}

interface HoverTrackItem {
  layoutId: string;
  hovered: boolean;
  onPointerEnter: () => void;
}

export function useHoverTrackItem(): HoverTrackItem | null {
  const track = use(Ctx);
  const key = useId();
  if (!track) return null;
  return {
    layoutId: track.layoutId,
    hovered: track.hovered === key,
    onPointerEnter: () => track.enter(key),
  };
}

/** The fill behind one item. It slides to the next one with its `layoutId`. */
export function ItemHighlight({
  layoutId,
  look = "hover",
}: {
  layoutId: string;
  /** What it says of the item: pointed at, chosen, or the thumb of a track. */
  look?: keyof typeof LOOKS;
}) {
  // Motion slides a highlight only when this differs from the last one's, and re-measures a
  // mounted one only when it changes. Tied to the item, content moving above causes no slide.
  const item = useId();
  return (
    <anim.span
      aria-hidden
      data-slot="item-highlight"
      initial={false}
      layoutId={layoutId}
      layoutDependency={item}
      transition={themeTransition.slow}
      {...stylex.props(styles.highlight, LOOKS[look])}
    />
  );
}
