import * as stylex from "@stylexjs/stylex";
import { iconGlyph } from "@/ui/icons/index";
import { type ComponentPropsWithoutRef } from "react";
import { focusedDraft, retainDraftFocus } from "@/ui/agent/composer-surface";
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

export function AgentDockToggle({
  open,
  onToggle,
  showLabel,
  hideLabel,
  shortcut,
}: {
  open: boolean;
  /** Gets the draft as well when the press left the caret there. */
  onToggle: (button: HTMLElement, draft: HTMLElement | null) => void;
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
      onClick={({ currentTarget }) => onToggle(currentTarget, focusedDraft(currentTarget))}
      variant="ghost"
      isIconOnly
      size="sm"
    >
      <GlyphSwap
        rest={<Icon glyph={iconGlyph("panel-r")} size="md" />}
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
      onMouseDown={retainDraftFocus}
      onClick={onToggle}
      variant="ghost"
      isIconOnly
      size="sm"
    >
      <GlyphSwap
        rest={<Icon glyph={iconGlyph("panel-l")} size="md" />}
        hover={<Icon glyph={iconGlyph(collapsed ? "sidebar-open" : "sidebar-close")} size="md" />}
      />
    </Tooltip.Button>
  );
}
