import type { Ref } from "react";
import { Disclosure } from "./disclosure";
import { Icon, type IconGlyph } from "./font-scale";
import { Tooltip } from "./tooltip";

export interface NavAction {
  label: string;
  icon: IconGlyph;
  onClick(): void;
  disabled?: boolean;
  /** For one that opens a dialog. */
  "aria-haspopup"?: "dialog";
  ref?: Ref<HTMLButtonElement>;
}

export interface NavToggle {
  label: string;
  controls: string;
  open: boolean;
  onToggle(): void;
}

export function NavActionButton({
  action: { label, icon, ...button },
}: {
  action: NavAction;
}) {
  return (
    <Tooltip.Button
      {...button}
      aria-label={label}
      variant="ghost"
      size="xs"
      isIconOnly
    >
      <Icon glyph={icon} size="sm" />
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
      size="xs"
      isIconOnly
    >
      <Disclosure.Indicator expanded={toggle.open} leading size="md" />
    </Tooltip.Button>
  );
}
