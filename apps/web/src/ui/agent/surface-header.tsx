import * as stylex from "@stylexjs/stylex";
import { iconGlyph } from "@/ui/icons/index";
import { type ComponentPropsWithoutRef, type MouseEvent } from "react";
import { clsx } from "clsx";
import { Tooltip, Icon, GlyphSwap } from "@flame/ui";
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

// Changing the available writing space should not end an editor selection.
function retainDraftFocus(event: MouseEvent<HTMLButtonElement>) {
  if (
    event.button === 0 &&
    event.currentTarget.ownerDocument.activeElement?.matches('[data-slot="composer-input"]')
  )
    event.preventDefault();
}

export function AgentDockToggle({
  open,
  onToggle,
  showLabel,
  hideLabel,
  shortcut,
}: {
  open: boolean;
  onToggle: (origin: HTMLButtonElement) => void;
  showLabel: string;
  hideLabel: string;
  shortcut?: string;
}) {
  return (
    <Tooltip.Button
      shortcut={shortcut}
      placement="bottom end"
      aria-expanded={open}
      aria-label={open ? hideLabel : showLabel}
      onMouseDown={retainDraftFocus}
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
    </Tooltip.Button>
  );
}

export function AgentDrawerToggle({
  collapsed,
  onToggle,
  expandLabel,
  collapseLabel,
  shortcut,
}: {
  collapsed: boolean;
  onToggle: () => void;
  expandLabel: string;
  collapseLabel: string;
  shortcut?: string;
}) {
  return (
    <Tooltip.Button
      shortcut={shortcut}
      placement="bottom start"
      aria-expanded={!collapsed}
      aria-label={collapsed ? expandLabel : collapseLabel}
      onMouseDown={retainDraftFocus}
      onClick={onToggle}
      variant="ghost"
      isIconOnly
      size="sm"
    >
      {collapsed ? (
        <Icon glyph={iconGlyph("panel-l")} size="md" />
      ) : (
        <GlyphSwap
          rest={<Icon glyph={iconGlyph("panel-l")} size="md" />}
          hover={<Icon glyph={iconGlyph("sidebar-close")} size="md" />}
        />
      )}
    </Tooltip.Button>
  );
}
