import * as stylex from "@stylexjs/stylex";
import { iconGlyph } from "@/ui/icons/index";
import { type ComponentPropsWithoutRef } from "react";
import { clsx } from "clsx";
import { Button, Tooltip, Icon, GlyphSwap } from "@flame/ui";
type AgentHeaderCorner = "window" | "drawer";

const styles = stylex.create({
  rightEdge: { transform: "scaleX(-1)" },
});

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
    <Tooltip>
      <Button
        aria-expanded={open}
        aria-label={open ? hideLabel : showLabel}
        onClick={(event) => onToggle(event.currentTarget)}
        variant="ghost"
        isIconOnly
        size="sm"
      >
        {open ? (
          <GlyphSwap
            rest={<Icon glyph={iconGlyph("panel-r")} size="md" />}
            hover={
              <Icon
                glyph={iconGlyph("sidebar-close")}
                size="md"
                {...stylex.props(styles.rightEdge)}
              />
            }
          />
        ) : (
          <Icon glyph={iconGlyph("panel-r")} size="md" />
        )}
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
        <Icon glyph={iconGlyph("panel-l")} size="md" />
      </Button>
      <Tooltip.Content>{collapsed ? expandLabel : collapseLabel}</Tooltip.Content>
    </Tooltip>
  );
}
