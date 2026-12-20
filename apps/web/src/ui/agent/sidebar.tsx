import { Button, Drawer, Icon } from "@flame/ui";
import type { ReactNode } from "react";
import { iconGlyph } from "@/ui/icons/index";

export function AgentSidebar({ label, children }: { label: string; children: ReactNode }) {
  return (
    <aside aria-label={label} className="agent-drawer" tabIndex={-1} data-focus-inset="">
      <div className="agent-drawer-surface">{children}</div>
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
            <Icon glyph={iconGlyph("sidebar-open")} size="md" />
          </Button>
        )
      }
      closeButton={
        <Button aria-label={collapseLabel} variant="ghost" isIconOnly size="sm">
          <Icon glyph={iconGlyph("sidebar-close")} size="md" />
        </Button>
      }
    >
      <AgentSidebar label={label}>{children}</AgentSidebar>
    </Drawer>
  );
}
