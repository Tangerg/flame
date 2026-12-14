import * as stylex from "@stylexjs/stylex";
import { iconGlyph } from "@/ui/icons/index";
import { type ComponentPropsWithoutRef } from "react";
import { clsx } from "clsx";
import { Button, Tooltip, Icon, GlyphSwap } from "@flame/ui";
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

const styles = stylex.create({
  rightEdge: { transform: "scaleX(-1)" },
});

export function PanelToggleIcon({ side, open }: { side: "left" | "right"; open: boolean }) {
  return (
    <GlyphSwap
      rest={<Icon glyph={iconGlyph(side === "left" ? "panel-l" : "panel-r")} />}
      hover={
        <Icon
          glyph={iconGlyph(open ? "sidebar-close" : "sidebar-open")}
          {...stylex.props(side === "right" && styles.rightEdge)}
        />
      }
    />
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
    <Tooltip>
      <Button
        aria-expanded={open}
        aria-label={open ? hideLabel : showLabel}
        onClick={(event) => onToggle(event.currentTarget)}
        variant="ghost"
        isIconOnly
        size="sm"
      >
        <PanelToggleIcon side="right" open={open} />
      </Button>
      <Tooltip.Content>{open ? hideLabel : showLabel}</Tooltip.Content>
    </Tooltip>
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
    <Tooltip>
      <Button
        aria-expanded={!collapsed}
        aria-label={collapsed ? expandLabel : collapseLabel}
        onClick={onToggle}
        variant="ghost"
        isIconOnly
        size="sm"
      >
        <PanelToggleIcon side="left" open={!collapsed} />
      </Button>
      <Tooltip.Content>{collapsed ? expandLabel : collapseLabel}</Tooltip.Content>
    </Tooltip>
  );
}
