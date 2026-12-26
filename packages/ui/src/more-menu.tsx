import { Ellipsis } from "@flame/icons/react";
import type { ReactNode, Ref } from "react";
import { Dropdown, type DropdownItemProps } from "./dropdown";
import { Icon, type IconGlyph } from "./font-scale";
import { Label } from "./menu-text";
import { Tooltip } from "./tooltip";

export interface MoreMenuProps {
  label: string;
  ref?: Ref<HTMLButtonElement>;
  children: ReactNode;
}

function MoreMenuRoot({ label, ref, children }: MoreMenuProps) {
  return (
    <Dropdown>
      <Tooltip.Button
        ref={ref}
        aria-label={label}
        variant="ghost"
        size="sm"
        isIconOnly
      >
        <Icon glyph={Ellipsis} />
      </Tooltip.Button>
      <Dropdown.Popover placement="bottom end" offset={6}>
        <Dropdown.Menu aria-label={label}>{children}</Dropdown.Menu>
      </Dropdown.Popover>
    </Dropdown>
  );
}

function MoreMenuItem({
  icon,
  label,
  ...item
}: { icon?: IconGlyph; label: string } & Omit<
  DropdownItemProps,
  "children" | "textValue"
>) {
  return (
    <Dropdown.Item {...item} textValue={label}>
      {icon && <Icon glyph={icon} size="md" />}
      <Label>{label}</Label>
    </Dropdown.Item>
  );
}

export const MoreMenu = Object.assign(MoreMenuRoot, { Item: MoreMenuItem });
