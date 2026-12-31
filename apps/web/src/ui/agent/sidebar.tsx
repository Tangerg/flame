import { Button, Drawer, focusBar, Icon } from "@flame/ui";
import { color, room } from "@flame/ui/tokens.stylex";
import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import type { ComponentPropsWithRef, ReactNode } from "react";
import { iconGlyph } from "@/ui/icons/index";

const styles = stylex.create({ surface: { [room.rowInk]: color.muted } });

/** The floor that navigation stands on, beside the work. */
export function AgentDrawerSurface({ className, ...props }: ComponentPropsWithRef<"div">) {
  return (
    <div
      {...props}
      className={clsx("agent-drawer-surface", stylex.props(styles.surface).className, className)}
    />
  );
}

export function AgentSidebar({ label, children }: { label: string; children: ReactNode }) {
  return (
    <aside
      aria-label={label}
      className={clsx("agent-drawer", stylex.props(focusBar.pane).className)}
      tabIndex={-1}
      data-focus-inset=""
    >
      <AgentDrawerSurface {...stylex.props(focusBar.surface)}>{children}</AgentDrawerSurface>
    </aside>
  );
}

export function AgentCompactSidebar({
  label,
  open,
  covered,
  expandLabel,
  collapseLabel,
  onOpenChange,
  children,
}: {
  label: string;
  open: boolean;
  covered: boolean;
  expandLabel: string;
  collapseLabel: string;
  onOpenChange(open: boolean): void;
  children: ReactNode;
}) {
  return (
    <Drawer
      label={label}
      open={open && !covered}
      onOpenChange={onOpenChange}
      controlClassName="agent-window-sidebar-control"
      trigger={
        covered ? null : (
          <Button aria-label={expandLabel} variant="ghost" isIconOnly size="sm">
            <Icon glyph={iconGlyph("sidebar-open")} />
          </Button>
        )
      }
      closeButton={
        <Button aria-label={collapseLabel} variant="ghost" isIconOnly size="sm">
          <Icon glyph={iconGlyph("sidebar-close")} />
        </Button>
      }
    >
      <AgentSidebar label={label}>{children}</AgentSidebar>
    </Drawer>
  );
}
