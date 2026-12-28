import * as stylex from "@stylexjs/stylex";
import { iconGlyph } from "@/ui/icons/index";
import type { ComponentPropsWithoutRef, MouseEvent } from "react";
import { focusedDraft } from "@/ui/agent/composer-surface";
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

function focusedInput(button: HTMLElement) {
  const active = button.ownerDocument.activeElement;
  return active instanceof HTMLElement && active.closest('.agent-conversation-pane [role="search"]')
    ? active
    : focusedDraft(button);
}

// A pointer toggle should leave typing and Find navigation uninterrupted.
function retainInputFocus(event: MouseEvent<HTMLElement>) {
  if (event.button === 0 && focusedInput(event.currentTarget)) event.preventDefault();
}

export function AgentDockToggle({
  open,
  onToggle,
  showLabel,
  hideLabel,
  shortcut,
}: {
  open: boolean;
  onToggle: (button: HTMLElement, input: HTMLElement | null) => void;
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
      onMouseDown={retainInputFocus}
      onClick={({ currentTarget }) => onToggle(currentTarget, focusedInput(currentTarget))}
      variant="ghost"
      isIconOnly
      size="sm"
    >
      <GlyphSwap
        rest={<Icon glyph={iconGlyph("panel-r")} />}
        hover={
          <Icon
            glyph={iconGlyph(open ? "sidebar-close" : "sidebar-open")}
            size="md"
            {...stylex.props(styles.rightEdge)}
          />
        }
      />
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
      onMouseDown={retainInputFocus}
      onClick={onToggle}
      variant="ghost"
      isIconOnly
      size="sm"
    >
      <GlyphSwap
        rest={<Icon glyph={iconGlyph("panel-l")} />}
        hover={<Icon glyph={iconGlyph(collapsed ? "sidebar-open" : "sidebar-close")} size="md" />}
      />
    </Tooltip.Button>
  );
}
