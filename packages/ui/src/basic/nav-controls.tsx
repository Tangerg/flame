import * as stylex from "@stylexjs/stylex";
import { ChevronDown } from "@flame/icons/react";
import type { Ref } from "react";
import { Icon, type IconGlyph } from "./font-scale";
import { Tooltip } from "./tooltip";
import { motion } from "../tokens.stylex";

export const navControls = stylex.create({
  slot: {
    "--control-height-sm": "var(--control-height-xs)",
    "--button-radius": "calc(var(--row-radius) - var(--spacing))",
    "--ring-offset-width": "0px",
  },
  chevron: {
    flexShrink: 0,
    transitionProperty: "rotate, opacity",
    transitionDuration: motion.fast,
    transitionTimingFunction: motion.easeState,
  },
  closed: { rotate: "-90deg" },
});

export interface NavAction {
  label: string;
  icon: IconGlyph;
  onClick(): void;
  disabled?: boolean;
  ref?: Ref<HTMLButtonElement>;
}

export interface NavToggle {
  label: string;
  controls: string;
  open: boolean;
  onToggle(): void;
}

export function NavActionButton({ action }: { action: NavAction }) {
  return (
    <Tooltip.Button
      ref={action.ref}
      aria-label={action.label}
      disabled={action.disabled}
      onClick={action.onClick}
      variant="ghost"
      size="sm"
      isIconOnly
    >
      <Icon glyph={action.icon} size="sm" />
    </Tooltip.Button>
  );
}

export function NavToggleButton({ toggle }: { toggle: NavToggle }) {
  return (
    <Tooltip.Button
      aria-label={toggle.label}
      aria-controls={toggle.controls}
      aria-expanded={toggle.open}
      onClick={toggle.onToggle}
      variant="ghost"
      size="sm"
      isIconOnly
    >
      <Icon
        glyph={ChevronDown}
        {...stylex.props(
          navControls.chevron,
          !toggle.open && navControls.closed,
        )}
      />
    </Tooltip.Button>
  );
}
