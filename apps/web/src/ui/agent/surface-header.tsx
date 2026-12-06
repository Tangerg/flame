import { iconGlyph } from "@/ui/icons/index";
import { type ComponentPropsWithoutRef } from "react";
import { clsx } from "clsx";
import { IconButton } from "@flame/ui";
type AgentHeaderCorner = "window" | "drawer";

interface AgentSurfaceHeaderProps extends ComponentPropsWithoutRef<"div"> {
  divider?: boolean;
  corner?: AgentHeaderCorner;
}

export function AgentSurfaceHeader({
  divider = true,
  corner,
  className,
  children,
  ...props
}: AgentSurfaceHeaderProps) {
  return (
    <div
      {...props}
      data-window-corner={corner === "window" ? "" : undefined}
      className={clsx(
        "agent-surface-header",
        corner === "drawer" && "agent-drawer-header",
        divider && "agent-surface-divider",
        className,
      )}
    >
      {children}
    </div>
  );
}

export function AgentDockToggle({
  open,
  onToggle,
  showLabel,
  hideLabel,
}: {
  open: boolean;
  onToggle: (origin: HTMLButtonElement) => void;
  showLabel: string;
  hideLabel: string;
}) {
  return (
    <div className="agent-dock-control">
      <IconButton
        icon={iconGlyph("panel-r")}
        hoverIcon={iconGlyph(open ? "x" : undefined)}
        size="sm"
        aria-expanded={open}
        aria-label={open ? hideLabel : showLabel}
        onClick={(event) => onToggle(event.currentTarget)}
      />
    </div>
  );
}

export function AgentDrawerToggle({
  collapsed,
  onToggle,
  expandLabel,
  collapseLabel,
}: {
  collapsed: boolean;
  onToggle: () => void;
  expandLabel: string;
  collapseLabel: string;
}) {
  return (
    <IconButton
      icon={iconGlyph("panel-l")}
      size="sm"
      aria-expanded={!collapsed}
      aria-label={collapsed ? expandLabel : collapseLabel}
      onClick={onToggle}
    />
  );
}
