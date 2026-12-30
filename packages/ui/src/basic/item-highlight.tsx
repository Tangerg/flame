import * as stylex from "@stylexjs/stylex";
import type { StyleXArray, StyleXStyles } from "@stylexjs/stylex";
import { motion as anim } from "motion/react";
import {
  createContext,
  use,
  useId,
  useMemo,
  useState,
  type ReactNode,
} from "react";
import {
  reducedSelectionTransition,
  useMotionDisabled,
  selectionTransition,
} from "../selection-motion";
import { radius, surface } from "../tokens.stylex";

interface HoverTrack {
  layoutId: string;
  hovered: string | null;
  enter: (key: string) => void;
}

const Ctx = createContext<HoverTrack | null>(null);

const host = stylex.create({ boxless: { display: "contents" } });

export function HoverTrack({
  children,
  styles,
}: {
  children: ReactNode;
  styles?: StyleXArray<StyleXStyles | null | false>;
}) {
  const layoutId = useId();
  const [hovered, setHovered] = useState<string | null>(null);
  const track = useMemo<HoverTrack>(
    () => ({ layoutId, hovered, enter: setHovered }),
    [layoutId, hovered],
  );
  return (
    <Ctx value={track}>
      <div
        data-slot="hover-track"
        {...stylex.props(host.boxless, styles)}
        onPointerLeave={() => setHovered(null)}
      >
        {children}
      </div>
    </Ctx>
  );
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

const highlight = stylex.create({
  fill: {
    position: "absolute",
    pointerEvents: "none",
    inset: 0,
    zIndex: -1,
    borderRadius: radius.row,
    backgroundColor: surface.navHover,
  },
});

export function ItemHighlight({
  layoutId,
  styles,
}: {
  layoutId: string;
  styles?: StyleXArray<StyleXStyles | null | false>;
}) {
  // Motion slides a highlight only when this differs from the last one's, and re-measures a
  // mounted one only when it changes. Tied to the item, content moving above causes no slide.
  const item = useId();
  const still = useMotionDisabled() || selectionTransition.duration === 0;
  return (
    <anim.span
      aria-hidden
      data-slot="item-highlight"
      initial={false}
      layoutId={still ? undefined : layoutId}
      layoutDependency={item}
      transition={still ? reducedSelectionTransition : selectionTransition}
      {...stylex.props(highlight.fill, styles)}
    />
  );
}
