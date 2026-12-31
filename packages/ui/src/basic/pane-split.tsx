import * as stylex from "@stylexjs/stylex";
import {
  createContext,
  use,
  useRef,
  useState,
  type ReactElement,
  type ReactNode,
} from "react";
import { Group, Panel, Separator } from "react-resizable-panels";
import { motion, room, space, surface } from "../tokens.stylex";
import { Retained, type Slide } from "./retained";

const styles = stylex.create({
  group: {
    flex: 1,
    width: "100%",
    minWidth: 0,
    minHeight: 0,
    containerType: "inline-size",
  },
  end: { display: "flex", justifyContent: "flex-end" },
  fades: {
    transitionProperty: "opacity",
    transitionDuration: motion.fast,
    transitionTimingFunction: motion.easeOut,
  },
  faded: { opacity: 0 },
  content: {
    // What the place around a split says of its bar goes for this one alone.
    [room.paneGrip]: "0px",
    flexShrink: 0,
    width: "100%",
    minWidth: 0,
    height: "100%",
  },
  handle: {
    position: "relative",
    width: 0,
    cursor: "col-resize",
    outline: "none",
    zIndex: "var(--layer-resizer)",
    color: {
      default: "transparent",
      ":is([data-separator=hover], [data-separator=active])":
        surface.controlEdge,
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
    // What the pointer meets: as wide as the library's own reach, and all there is in a drag.
    "::before": {
      content: '""',
      position: {
        default: "absolute",
        ":is([data-separator=active])": "fixed",
      },
      insetBlock: 0,
      insetInline: { default: -5, ":is([data-separator=active])": 0 },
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

const SlideContext = createContext<Slide>("none");

export interface PaneSplitPaneProps {
  id: string;
  defaultSize?: number | string;
  minSize?: number | string;
  maxSize?: number | string;
  collapsed?: boolean;
  align?: "end";
  children: ReactNode;
}

function Pane({
  collapsed = false,
  minSize,
  maxSize,
  align,
  children,
  ...props
}: PaneSplitPaneProps) {
  const slide = use(SlideContext);
  return (
    <Panel
      {...props}
      {...stylex.props(
        align === "end" && styles.end,
        slide === "panel" && styles.fades,
        collapsed && slide !== "drawer" && styles.faded,
      )}
      minSize={collapsed ? 0 : minSize}
      maxSize={collapsed ? 0 : maxSize}
      style={{ overflow: "clip" }}
    >
      <Retained
        shown={!collapsed}
        slide={slide}
        data-pane-content=""
        {...stylex.props(styles.content)}
      >
        {children}
      </Retained>
    </Panel>
  );
}

type Slot = ReactElement<PaneSplitPaneProps> | false | null;
type Layout = Record<string, number>;

export interface PaneSplitProps {
  children: [Slot, Slot];
  resizeLabel: string | null;
  /**
   * How a pane opens and closes. A `panel` fades on its way, a `drawer` moves with what the
   * window shows above it, and `none` changes the page at once.
   */
  slide?: Slide;
  defaultLayout?: Readonly<Layout> | null;
  onLayoutCommit?(layout: Layout): void;
}

/** The share a pane's content is laid out for while the pane slides past it. */
function heldShare(before: number, after: number) {
  if (after === 0) return before;
  return before === 0 ? after : Math.min(before, after);
}

function PaneSplitRoot({
  children: [first, second],
  resizeLabel,
  slide = "panel",
  defaultLayout,
  onLayoutCommit,
}: PaneSplitProps) {
  const [initial] = useState(() => defaultLayout ?? undefined);
  const group = useRef<HTMLDivElement>(null);
  const shares = useRef<Layout>({});
  const open =
    first && second && !first.props.collapsed && !second.props.collapsed;
  const handleLabel = open ? resizeLabel : null;
  return (
    <Group
      {...stylex.props(styles.group)}
      elementRef={group}
      data-slot="pane-split"
      data-slide={slide}
      data-open={open ? "" : undefined}
      defaultLayout={initial}
      // Its cursor is a rule for every element of the page.
      disableCursor
      disabled={!handleLabel}
      onLayoutChange={(layout) => {
        for (const pane of group.current?.children ?? []) {
          const after = layout[pane.id];
          if (after === undefined) continue;
          const held = heldShare(shares.current[pane.id] ?? 0, after);
          const content = pane.querySelector<HTMLElement>(
            "[data-pane-content]",
          );
          if (content && held > 0) content.style.minWidth = `${held}cqi`;
        }
        shares.current = layout;
      }}
      onLayoutChanged={(layout, meta) => {
        if (meta.isUserInteraction)
          onLayoutCommit?.(meta.requestedLayout ?? layout);
      }}
    >
      <SlideContext value={slide}>
        {first}
        {handleLabel && (
          <Separator
            aria-label={handleLabel}
            {...stylex.props(styles.handle)}
          />
        )}
        {second}
      </SlideContext>
    </Group>
  );
}

export const PaneSplit = Object.assign(PaneSplitRoot, { Pane });
