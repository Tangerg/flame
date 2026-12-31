import * as stylex from "@stylexjs/stylex";
import { useLayoutEffect, useRef, type ReactNode, type Ref } from "react";
import { actionVisibility } from "../action-visibility";
import { ScrollFrame } from "../basic/scroll-frame";
import { frame } from "../basic/scroll-frame.stylex";
import { radius, room, space } from "../tokens.stylex";
import { trackReadingWidth } from "./reading-width";
import { reading } from "./reading.stylex";

const WIDTH = `max(100%, min(var(--figure-width, 0px), ${reading.width} - 2 * ${room.wideMargin}))`;

const styles = stylex.create({
  frame: {
    position: "relative",
    width: WIDTH,
    marginInline: `calc((100% - ${WIDTH}) / 2)`,
  },
  drawn: (width: number) => ({ "--figure-width": `${width}px` }),
  // They lie over the drawing, which can reach into the corner.
  actions: {
    position: "absolute",
    zIndex: 1,
    insetBlockStart: space.s1,
    insetInlineEnd: space.s1,
    borderRadius: radius.button,
    backgroundColor: room.ground,
  },
  // A tall drawing scrolls within its frame like source, so what follows stays near.
  stage: {
    maxHeight: "min(36rem, 70dvh)",
    overscrollBehavior: "contain auto",
    paddingBlockEnd: frame.railRoom,
  },
});

export interface FigureFrameProps {
  label: string;
  /** How wide the drawing is by itself. A wide one gets a little smaller, then scrolls. */
  width?: number;
  /** Commands over its corner, shown on approach. */
  actions?: ReactNode;
  /** What scrolls and takes the focus. */
  stageRef?: Ref<HTMLDivElement>;
  /** The drawing as an `svg`. */
  children: ReactNode;
}

/**
 * Holds a drawing among text. In a `ReadingList`, one that does not fit takes the free room
 * beside the text, up to `room.wideMargin` from the edge.
 */
export function FigureFrame({
  label,
  width,
  actions,
  stageRef,
  children,
}: FigureFrameProps) {
  const own = useRef<HTMLDivElement>(null);
  const isDrawn = width !== undefined;
  useLayoutEffect(
    () => (isDrawn ? trackReadingWidth(own.current!) : undefined),
    [isDrawn],
  );
  return (
    <div
      ref={own}
      data-slot="figure-frame"
      data-approach="text"
      {...stylex.props(styles.frame, isDrawn && styles.drawn(width))}
    >
      {actions && (
        <span
          data-on-approach="text"
          {...stylex.props(styles.actions, actionVisibility.shown)}
        >
          {actions}
        </span>
      )}
      <ScrollFrame
        ref={stageRef}
        role="img"
        aria-label={label}
        dir="ltr"
        data-slot="figure-stage"
        data-focus-inset=""
        className={stylex.props(styles.stage).className}
      >
        {children}
      </ScrollFrame>
    </div>
  );
}
