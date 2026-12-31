import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import type { ComponentPropsWithRef, ReactNode } from "react";
import { Drawer, focusBar } from "@flame/ui";
import { color, room } from "@flame/ui/tokens.stylex";
import { plane } from "./planes";
import { AgentSidebarToggle } from "./window-buttons";

const styles = stylex.create({
  rail: {
    [room.rowInk]: color.muted,
    position: "relative",
    display: "flex",
    width: "100%",
    height: "100%",
    minWidth: 0,
    flexDirection: "column",
    contain: "layout paint",
  },
  sidebar: { position: "relative", height: "100%" },
});

/** Navigation on the floor of the window, beside the work. */
export function AgentRail({ className, ...props }: ComponentPropsWithRef<"div">) {
  return <div {...props} className={clsx(stylex.props(styles.rail).className, className)} />;
}

const SIDEBAR = "data-agent-sidebar";

export function closestSidebar(element: Element): HTMLElement | null {
  return element.closest<HTMLElement>(`[${SIDEBAR}]`);
}

export function shownSidebar(document: Document): HTMLElement | null {
  return document.querySelector<HTMLElement>(`[${SIDEBAR}]`);
}

export function AgentSidebar({ label, children }: { label: string; children: ReactNode }) {
  return (
    <aside
      {...{ [SIDEBAR]: "" }}
      aria-label={label}
      tabIndex={-1}
      data-focus-inset=""
      {...stylex.props(focusBar.pane, styles.sidebar)}
    >
      <AgentRail data-focus-bar="" {...stylex.props(focusBar.surface)}>
        {children}
      </AgentRail>
    </aside>
  );
}

export function AgentCompactSidebar({
  label,
  open,
  covered,
  expandLabel,
  collapseLabel,
  shortcut,
  onOpenChange,
  children,
}: {
  label: string;
  open: boolean;
  covered: boolean;
  expandLabel: string;
  collapseLabel: string;
  shortcut?: string;
  onOpenChange(open: boolean): void;
  children: ReactNode;
}) {
  const toggle = (collapsed: boolean) => (
    <AgentSidebarToggle
      collapsed={collapsed}
      expandLabel={expandLabel}
      collapseLabel={collapseLabel}
      shortcut={shortcut}
    />
  );
  return (
    <Drawer
      label={label}
      open={open && !covered}
      onOpenChange={onOpenChange}
      trigger={covered ? null : toggle(true)}
      closeButton={toggle(false)}
    >
      <div {...stylex.props(plane.floor, styles.sidebar)}>
        <AgentSidebar label={label}>{children}</AgentSidebar>
      </div>
    </Drawer>
  );
}
