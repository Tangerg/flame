import * as stylex from "@stylexjs/stylex";
import { use, type ComponentProps, type ReactNode, type Ref } from "react";
import { focusBar, Tabs, Tooltip, ViewTabs } from "@flame/ui";
import { motion, room, space } from "@flame/ui/tokens.stylex";
import { seam } from "./planes";
import { shell, windowBar } from "./shell.stylex";
import { HeaderEnd, HeaderStart } from "./surface-header";

const styles = stylex.create({
  row: {
    [room.paneGrip]: `calc(${shell.gap} / 2)`,
    position: "relative",
    display: "flex",
    minHeight: 0,
    flex: 1,
    // The workbench reads the resolved inter-pane gap even when the split is closed.
    columnGap: shell.gap,
  },
  controls: {
    position: "absolute",
    insetBlockStart: 0,
    insetInlineEnd: space.s1_5,
    zIndex: "calc(var(--layer-drawer) - 1)",
    display: "flex",
    height: windowBar.height,
    alignItems: "center",
    gap: space.s1,
  },
  dock: {
    position: "relative",
    display: "flex",
    flexDirection: "column",
    width: "100%",
    height: "100%",
    minWidth: 0,
    minHeight: 0,
    overflow: "hidden",
    contain: "layout paint",
  },
  beside: {
    marginInlineStart: shell.gap,
    width: `calc(100% - ${shell.gap})`,
    transitionProperty: "opacity",
    transitionDuration: motion.fast,
    transitionTimingFunction: motion.easeOut,
  },
  // Its header is gone, and what is below keeps its place while it fades.
  closed: {
    paddingBlockStart: windowBar.height,
    visibility: "hidden",
    opacity: 0,
    transitionProperty: "opacity, visibility",
  },
});

/** The views beside the conversation, or the one that takes the place of both. */
export function AgentContextDock({
  presentation,
  open,
  value,
  onValueChange,
  children,
  ...props
}: Omit<ComponentProps<"aside">, "className" | "style"> & {
  presentation: "dock" | "main";
  open: boolean;
  value: string | null;
  onValueChange: (value: string | null) => void;
}) {
  const beside = presentation === "dock";
  const corner = use(HeaderStart);
  return (
    <ViewTabs
      value={value}
      onValueChange={onValueChange}
      render={
        <aside
          {...props}
          {...stylex.props(
            focusBar.pane,
            focusBar.surface,
            styles.dock,
            beside && [seam.start, styles.beside, !open && styles.closed],
          )}
        />
      }
    >
      <HeaderStart value={beside ? "free" : corner}>{children}</HeaderStart>
    </ViewTabs>
  );
}

export function AgentDockPanel({
  value,
  presentation,
  children,
  ...props
}: Omit<ComponentProps<"div">, "role" | "hidden" | "inert"> & {
  value: string;
  presentation: "dock" | "main" | "companion";
}) {
  return (
    <Tabs.Panel
      {...props}
      value={value}
      keepMounted
      // The host retains inactive layout so WebKit preserves native scroll positions.
      hidden={false}
      role={presentation === "dock" ? "tabpanel" : "region"}
      {...(presentation === "companion" ? { inert: false } : {})}
    >
      <Tooltip.Provider>{children}</Tooltip.Provider>
    </Tabs.Panel>
  );
}

/** The conversation and its Dock, with the buttons that stay at the end of the window's bar. */
export function AgentDockRow({
  ref,
  controls,
  children,
}: {
  ref?: Ref<HTMLDivElement>;
  controls?: ReactNode;
  children: ReactNode;
}) {
  return (
    <div ref={ref} {...stylex.props(styles.row)}>
      {/* The tab strip and the window controls share one toolbar across the split. */}
      <Tooltip.Provider>
        <HeaderEnd value={controls ? "dock" : "free"}>{children}</HeaderEnd>
        {controls ? <div {...stylex.props(styles.controls)}>{controls}</div> : null}
      </Tooltip.Provider>
    </div>
  );
}
