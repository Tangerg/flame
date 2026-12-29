import { Separator as ResizeHandle } from "react-resizable-panels";
import * as stylex from "@stylexjs/stylex";
import type { ComponentProps, ReactNode, Ref } from "react";
import { clsx } from "clsx";
import { Tabs, Tooltip, ViewTabs } from "@flame/ui";

export function AgentDockSeparator({ label }: { label: string }) {
  return <ResizeHandle aria-label={label} className="agent-pane-resizer" />;
}

const styles = stylex.create({
  row: {
    display: "flex",
    minHeight: 0,
    flex: 1,
    // The workbench reads the resolved inter-pane gap even when the split is closed.
    columnGap: "var(--island-inset, 0px)",
  },
});

export function AgentContextDock({
  children,
  className,
  value,
  onValueChange,
  ...props
}: ComponentProps<"aside"> & {
  value: string | null;
  onValueChange?: (value: string | null) => void;
}) {
  return (
    <ViewTabs
      value={value}
      onValueChange={onValueChange}
      render={<aside {...props} className={clsx("agent-context-dock", className)} />}
    >
      {children}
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

export function AgentDockRow({
  open,
  presentation,
  ref,
  children,
}: {
  open: boolean;
  presentation: "dock" | "main";
  ref?: Ref<HTMLDivElement>;
  children: ReactNode;
}) {
  return (
    <div
      ref={ref}
      className={clsx("agent-dock-row", stylex.props(styles.row).className)}
      data-dock={open ? "open" : "collapsed"}
      data-presentation={presentation}
    >
      {/* The tab strip and the window controls share one toolbar across the split. */}
      <Tooltip.Provider>{children}</Tooltip.Provider>
    </div>
  );
}
