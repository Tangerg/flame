import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import { useState, type ReactElement, type ReactNode } from "react";
import { Group, Panel, Separator } from "react-resizable-panels";
import { space, surface } from "./tokens.stylex";

const styles = stylex.create({
  group: {
    flex: 1,
    width: "100%",
    minWidth: 0,
    minHeight: 0,
    containerType: "inline-size",
  },
  end: { display: "flex", justifyContent: "flex-end" },
  handle: {
    position: "relative",
    width: 0,
    cursor: "col-resize",
    outline: "none",
    zIndex: "var(--layer-resizer, 1)",
    color: {
      default: "var(--pane-grip, var(--border-strong))",
      ":is([data-separator=hover], [data-separator=active])":
        surface.controlEdge,
      ":focus-visible": "var(--focus)",
      "@media (forced-colors: active)": {
        default: "CanvasText",
        ":focus-visible": "Highlight",
      },
    },
    forcedColorAdjust: "none",
    transition: "color var(--polish-fast)",
    "::after": {
      content: '""',
      pointerEvents: "none",
      position: "absolute",
      insetBlock: 0,
      marginBlock: "auto",
      insetInlineStart: "calc(var(--pane-grip-offset, 0px) - 1px)",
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
    />
  );
}

type Slot = ReactElement<PaneSplitPaneProps> | false | null;
type Layout = Record<string, number>;

export interface PaneSplitProps {
  children: [Slot, Slot];
  resizeLabel: string | null;
  handleClassName?: string;
  defaultLayout?: Readonly<Layout> | null;
  onLayoutChange?(layout: Layout): void;
  onLayoutCommit?(layout: Layout): void;
}

function PaneSplitRoot({
  children: [first, second],
  resizeLabel,
  handleClassName,
  defaultLayout,
  onLayoutChange,
  onLayoutCommit,
}: PaneSplitProps) {
  const [initial] = useState(() => defaultLayout ?? undefined);
  const handleLabel =
    first && second && !first.props.collapsed && !second.props.collapsed
      ? resizeLabel
      : null;
  return (
    <Group
      {...stylex.props(styles.group)}
      data-slot="pane-split"
      defaultLayout={initial}
      disabled={!handleLabel}
      onLayoutChange={onLayoutChange}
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
