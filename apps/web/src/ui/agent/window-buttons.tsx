import * as stylex from "@stylexjs/stylex";
import type { ComponentProps, MouseEvent } from "react";
import { GlyphSwap, Icon, Tooltip } from "@flame/ui";
import { iconGlyph } from "@/ui/icons/index";
import { focusedDraft } from "./draft-focus";
import { windowBar } from "./shell.stylex";
import { inConversationFind } from "./surface-header";

const styles = stylex.create({
  sidebar: {
    position: "absolute",
    insetBlockStart: windowBar.centre,
    insetInlineStart: windowBar.sidebarButton,
    translate: "0 -50%",
    // Over what the window shows, and under a drawer.
    zIndex: "calc(var(--layer-drawer) - 1)",
  },
  rightEdge: { transform: "scaleX(-1)" },
});

function focusedInput(button: HTMLElement) {
  const active = button.ownerDocument.activeElement;
  return active instanceof HTMLElement && inConversationFind(active)
    ? active
    : focusedDraft(button);
}

// A pointer toggle should leave typing and Find navigation uninterrupted.
function retainInputFocus(event: MouseEvent<HTMLElement>) {
  if (event.button === 0 && focusedInput(event.currentTarget)) event.preventDefault();
}

const SIDEBAR_TOGGLE = "data-sidebar-toggle";

/** The button that brings a hidden sidebar back. */
export function sidebarToggle(document: Document): HTMLButtonElement | null {
  return document.querySelector<HTMLButtonElement>(`[${SIDEBAR_TOGGLE}]`);
}

export function AgentSidebarToggle({
  collapsed,
  expandLabel,
  collapseLabel,
  ...props
}: Omit<
  ComponentProps<typeof Tooltip.Button>,
  "aria-label" | "aria-expanded" | "className" | "children"
> & {
  collapsed: boolean;
  expandLabel: string;
  collapseLabel: string;
}) {
  return (
    <Tooltip.Button
      placement="bottom start"
      onMouseDown={retainInputFocus}
      {...props}
      {...{ [SIDEBAR_TOGGLE]: "" }}
      aria-expanded={!collapsed}
      aria-label={collapsed ? expandLabel : collapseLabel}
      variant="ghost"
      isIconOnly
      size="sm"
      {...stylex.props(styles.sidebar)}
    >
      <GlyphSwap
        rest={<Icon glyph={iconGlyph("panel-l")} />}
        hover={<Icon glyph={iconGlyph(collapsed ? "sidebar-open" : "sidebar-close")} size="md" />}
      />
    </Tooltip.Button>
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
