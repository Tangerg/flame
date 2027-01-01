import * as stylex from "@stylexjs/stylex";
import {
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type KeyboardEvent,
  type ReactNode,
} from "react";
import { onResize } from "../resize";
import { motion, room, space, surface } from "../tokens.stylex";
import { vocab } from "../vocabulary";
import { Retained, type Slide } from "./retained";

const STEP = 16;

const styles = stylex.create({
  split: {
    isolation: "isolate",
    display: "flex",
    flex: 1,
    width: "100%",
    minWidth: 0,
    minHeight: 0,
  },
  pane: {
    // What the place around a split says of its bar goes for this one alone.
    [room.paneGrip]: "0px",
    isolation: "isolate",
    minWidth: 0,
    overflow: "clip",
  },
  side: { flex: "none" },
  main: { flex: "1 1 0" },
  // What is out of sight keeps its place, so the two lie on top of each other.
  above: { zIndex: 1 },
  content: { width: "100%", height: "100%" },
  moving: {
    // WebKit does not run a transition of `margin-inline`.
    transitionProperty: "margin-inline-start, margin-inline-end, opacity",
    transitionDuration: "var(--dur-drawer)",
    transitionTimingFunction: "var(--ease-drawer)",
  },
  gone: { opacity: 0 },
  handle: {
    position: "relative",
    zIndex: 2,
    flex: "none",
    width: 0,
    cursor: "col-resize",
    outline: "none",
    touchAction: "none",
    color: {
      default: "transparent",
      ":is(:hover, :active)": surface.controlEdge,
      ":focus-visible": "var(--focus)",
      "@media (forced-colors: active)": {
        default: "CanvasText",
        ":focus-visible": "Highlight",
      },
    },
    forcedColorAdjust: "none",
    transitionProperty: "color",
    transitionDuration: motion.color,
    transitionTimingFunction: motion.easeState,
    // What the pointer meets. During a drag it is the whole window, which keeps the cursor.
    "::before": {
      content: '""',
      position: { default: "absolute", ":active": "fixed" },
      insetBlock: 0,
      insetInline: {
        default: -5,
        "@media (pointer: coarse)": -10,
        ":active": 0,
      },
    },
    "::after": {
      content: '""',
      pointerEvents: "none",
      position: "absolute",
      insetBlock: 0,
      marginBlock: "auto",
      insetInlineStart: `calc(${room.paneGrip} - 1px)`,
      width: 2,
      height: `min(100%, ${space.s9})`,
      borderRadius: 1,
      backgroundColor: "currentColor",
    },
  },
});

type Edge = "start" | "end";

interface HandleProps {
  label: string;
  edge: Edge;
  sideId: string;
  /** The width the side pane gets for a wish. */
  within(wish: number): string;
  onWidthCommit(width: number | null): void;
}

function sideOf(handle: HTMLElement, edge: Edge): HTMLElement {
  return (
    edge === "start" ? handle.previousElementSibling : handle.nextElementSibling
  ) as HTMLElement;
}

function Handle({ label, edge, sideId, within, onWidthCommit }: HandleProps) {
  const handle = useRef<HTMLDivElement>(null);
  const drag = useRef<{ from: number; width: number; way: 1 | -1 } | null>(
    null,
  );

  useLayoutEffect(() => {
    const element = handle.current!;
    const split = element.parentElement!;
    const side = sideOf(element, edge);
    const stop = onResize([side, split], () => {
      const share = Math.round((100 * side.offsetWidth) / split.clientWidth);
      return () => element.setAttribute("aria-valuenow", String(share));
    });
    return () => {
      stop();
      side.style.flexBasis = "";
    };
  }, [edge]);

  // Whether the side pane gets wider or narrower on the way to the right.
  const wayOf = (element: HTMLElement) =>
    (getComputedStyle(element).direction === "rtl") === (edge === "end")
      ? 1
      : -1;

  // React sets the width. What is tried out stands over it until it is settled.
  const attempt = (side: HTMLElement, wish: number) => {
    side.style.flexBasis = within(wish);
  };
  const settle = (side: HTMLElement, before: number) => {
    const width = side.offsetWidth;
    side.style.flexBasis = "";
    if (width !== before) onWidthCommit(width);
  };

  const step = (event: KeyboardEvent<HTMLDivElement>) => {
    if (event.altKey || event.ctrlKey || event.metaKey) return;
    const { currentTarget } = event;
    const side = sideOf(currentTarget, edge);
    const width = side.offsetWidth;
    const way = wayOf(currentTarget);
    const wish = {
      ArrowLeft: width - way * STEP,
      ArrowRight: width + way * STEP,
      Home: 0,
      End: currentTarget.parentElement!.clientWidth,
    }[event.key];
    if (wish === undefined) return;
    event.preventDefault();
    attempt(side, wish);
    settle(side, width);
  };

  return (
    <div
      ref={handle}
      role="separator"
      tabIndex={0}
      aria-label={label}
      aria-orientation="vertical"
      aria-controls={sideId}
      // The focus and the selection stay with what is read.
      onMouseDown={(event) => event.preventDefault()}
      onPointerDown={({ button, clientX, currentTarget, pointerId }) => {
        if (button !== 0) return;
        currentTarget.setPointerCapture(pointerId);
        drag.current = {
          from: clientX,
          width: sideOf(currentTarget, edge).offsetWidth,
          way: wayOf(currentTarget),
        };
      }}
      onPointerMove={({ clientX, currentTarget }) => {
        if (!drag.current) return;
        const { from, width, way } = drag.current;
        attempt(sideOf(currentTarget, edge), width + way * (clientX - from));
      }}
      onLostPointerCapture={({ currentTarget }) => {
        if (!drag.current) return;
        settle(sideOf(currentTarget, edge), drag.current.width);
        drag.current = null;
      }}
      onDoubleClick={() => onWidthCommit(null)}
      onKeyDown={step}
      {...stylex.props(styles.handle)}
    />
  );
}

export interface PaneSplitProps {
  /** The part that stays. It has the room that the one at its side leaves. */
  children: ReactNode;
  side?: ReactNode;
  edge: Edge;
  /** Without a `side` there is only the main part. */
  shows: "both" | "main" | "side";
  /** The width its reader gave the side in pixels. By default, it has `defaultWidth`. */
  width: number | null;
  defaultWidth: number;
  minWidth: number;
  maxWidth?: number;
  /** What the main part keeps of the room both have. */
  minMainWidth: number;
  onWidthCommit(width: number | null): void;
  /** Without one the widths stay as they are. */
  resizeLabel: string | null;
  slide?: Slide;
}

/**
 * Two areas next to each other. The one at the side has a width of its own, which it keeps
 * when the window or the other changes, and while it is out of sight.
 */
export function PaneSplit({
  children,
  side,
  edge,
  shows,
  width,
  defaultWidth,
  minWidth,
  maxWidth,
  minMainWidth,
  onWidthCommit,
  resizeLabel,
  slide = "none",
}: PaneSplitProps) {
  const sideId = useId();
  const [beside, setBeside] = useState(shows === "both");
  if (shows !== "side" && beside !== (shows === "both")) {
    setBeside(shows === "both");
  }
  const most = `100% - ${minMainWidth}px`;
  const within = (wish: number) =>
    `clamp(${minWidth}px, ${wish}px, ${maxWidth ? `min(${maxWidth}px, ${most})` : most})`;
  const sideWidth = within(width ?? defaultWidth);
  const [towardsMain, towardsSide] =
    edge === "start"
      ? (["marginInlineEnd", "marginInlineStart"] as const)
      : (["marginInlineStart", "marginInlineEnd"] as const);
  // What the side covers keeps the width it is going to have again.
  const mainWidth = beside ? `(100% - ${sideWidth})` : "100%";

  const sidePane = side !== undefined && (
    <div
      id={sideId}
      {...stylex.props(
        styles.pane,
        styles.side,
        shows === "side" && styles.above,
        slide === "drawer" && [styles.moving, shows === "main" && styles.gone],
      )}
      style={{
        width: shows === "side" ? "100%" : sideWidth,
        [towardsMain]: shows === "main" ? `calc(-1 * ${sideWidth})` : undefined,
      }}
    >
      <Retained
        shown={shows !== "main"}
        slide={slide}
        {...stylex.props(styles.content)}
      >
        {side}
      </Retained>
    </div>
  );
  const handle = side !== undefined &&
    shows === "both" &&
    resizeLabel !== null && (
      <Handle
        label={resizeLabel}
        edge={edge}
        sideId={sideId}
        within={within}
        onWidthCommit={onWidthCommit}
      />
    );

  return (
    <div data-slot="pane-split" {...stylex.props(styles.split)}>
      {edge === "start" && sidePane}
      {edge === "start" && handle}
      <div
        {...stylex.props(
          styles.pane,
          styles.main,
          shows !== "side" && styles.above,
          slide === "drawer" && vocab.ground,
        )}
        style={
          shows === "side"
            ? {
                flex: "none",
                width: `calc(${mainWidth})`,
                [towardsSide]: `calc(-1 * ${mainWidth})`,
              }
            : undefined
        }
      >
        <Retained shown={shows !== "side"} {...stylex.props(styles.content)}>
          {children}
        </Retained>
      </div>
      {edge === "end" && handle}
      {edge === "end" && sidePane}
    </div>
  );
}
