import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import { useRef, useState, type ReactElement, type ReactNode } from "react";
import { Group, Panel, Separator } from "react-resizable-panels";
import { motion, room, space, surface } from "../tokens.stylex";

const styles = stylex.create({
  group: {
    flex: 1,
    width: "100%",
    minWidth: 0,
    minHeight: 0,
    containerType: "inline-size",
  },
  end: { display: "flex", justifyContent: "flex-end" },
  content: {
    flexShrink: 0,
    width: "100%",
    minWidth: "var(--pane-held-width, 0px)",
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
  collapsed,
  minSize,
  maxSize,
  align,
  children,
  ...props
}: PaneSplitPaneProps) {
  return (
    <Panel
      {...props}
      {...stylex.props(align === "end" && styles.end)}
      inert={collapsed}
      aria-hidden={collapsed || undefined}
      minSize={collapsed ? 0 : minSize}
      maxSize={collapsed ? 0 : maxSize}
      style={{ overflow: "clip" }}
    >
      <div {...stylex.props(styles.content)}>{children}</div>
    </Panel>
  );
}

type Slot = ReactElement<PaneSplitPaneProps> | false | null;
type Layout = Record<string, number>;

export interface PaneSplitProps {
  children: [Slot, Slot];
  resizeLabel: string | null;
  handleClassName?: string;
  /**
   * How a pane opens and closes. A `drawer` moves with what the window shows above it, and
   * `none` changes the page at once.
   */
  slide?: "panel" | "drawer" | "none";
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
  handleClassName,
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
      disabled={!handleLabel}
      onLayoutChange={(layout) => {
        for (const pane of group.current?.children ?? []) {
          const after = layout[pane.id];
          if (after === undefined) continue;
          const held = heldShare(shares.current[pane.id] ?? 0, after);
          if (held > 0) {
            (pane as HTMLElement).style.setProperty(
              "--pane-held-width",
              `${held}cqi`,
            );
          }
        }
        shares.current = layout;
      }}
      onLayoutChanged={(layout, meta) => {
        if (meta.isUserInteraction)
          onLayoutCommit?.(meta.requestedLayout ?? layout);
      }}
    >
      {first}
      {handleLabel && (
        <Separator
          aria-label={handleLabel}
          className={clsx(
            stylex.props(styles.handle).className,
            handleClassName,
          )}
        />
      )}
      {second}
    </Group>
  );
}

export const PaneSplit = Object.assign(PaneSplitRoot, { Pane });
