import type { ReactElement } from "react";
import { Dropdown, type DropdownItemProps } from "../basic/dropdown";
import { Icon, type IconGlyph } from "../basic/font-scale";
import { Label } from "../basic/menu-text";

/** An action runs immediately, takes focus after closing, or opens a submenu. */
export type MenuAction = {
  id: string;
  label: string;
  icon?: IconGlyph;
} & Pick<
  DropdownItemProps,
  "disabled" | "variant" | "shortcut" | "aria-current"
> &
  (
    | { onClick(): void; onAfterClose?: never; items?: never }
    | { onAfterClose(): void; onClick?: never; items?: never }
    | {
        items: MenuActionsProps["items"];
        onClick?: never;
        onAfterClose?: never;
      }
  );

export interface MenuActionsProps {
  items: readonly (MenuAction | false | null | undefined)[];
}

function entries(items: MenuActionsProps["items"]) {
  const rows: ReactElement[] = [];
  for (const item of items) {
    if (!item) continue;
    const { id, label, icon, items: children, ...action } = item;
    const nested = children && entries(children);
    if (nested && !nested.length) continue;
    const row = (
      <Dropdown.Item key={id} textValue={label} {...action}>
        {icon && <Icon glyph={icon} />}
        <Label>{label}</Label>
        {nested && <Dropdown.SubmenuIndicator />}
      </Dropdown.Item>
    );
    rows.push(
      nested ? (
        <Dropdown.SubmenuTrigger key={id}>
          {row}
          <Dropdown.Popover placement="right top" aria-label={label}>
            <Dropdown.Menu>{nested}</Dropdown.Menu>
          </Dropdown.Popover>
        </Dropdown.SubmenuTrigger>
      ) : (
        row
      ),
    );
  }
  return rows;
}

/** Share a set of actions between dropdown and context menus. */
export function MenuActions({ items }: MenuActionsProps) {
  return entries(items);
}
