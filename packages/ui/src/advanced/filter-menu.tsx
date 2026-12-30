import type { ReactNode } from "react";
import { ListFilter } from "@flame/icons/react";
import { Dropdown } from "../basic/dropdown";
import { Icon } from "../basic/font-scale";
import { Tooltip } from "../basic/tooltip";

export interface FilterMenuProps {
  /** Names the button, with how many of its filters are on. */
  label: string;
  /** It narrows the list at the moment. */
  isActive: boolean;
  /** `ChoiceMenu.Group` and `FilterMenu.Toggle`. */
  children: ReactNode;
}

/** What narrows a list besides its search, in one menu beside it. */
function FilterMenuRoot({ label, isActive, children }: FilterMenuProps) {
  return (
    <Dropdown>
      <Tooltip.Button
        aria-label={label}
        variant={isActive ? "tertiary" : "ghost"}
        isIconOnly
      >
        <Icon glyph={ListFilter} />
      </Tooltip.Button>
      <Dropdown.Popover placement="bottom end">
        <Dropdown.Menu aria-label={label}>{children}</Dropdown.Menu>
      </Dropdown.Popover>
    </Dropdown>
  );
}

function FilterMenuToggle({
  isOn,
  onChange,
  children,
}: {
  isOn: boolean;
  onChange(isOn: boolean): void;
  children: string;
}) {
  return (
    <Dropdown.Section
      aria-label={children}
      selectionMode="multiple"
      selectedKeys={isOn ? ["on"] : []}
      onSelectionChange={(keys) => onChange(keys.has("on"))}
    >
      <Dropdown.Item id="on">
        {children}
        <Dropdown.ItemIndicator placement="end" />
      </Dropdown.Item>
    </Dropdown.Section>
  );
}

export const FilterMenu = Object.assign(FilterMenuRoot, {
  Toggle: FilterMenuToggle,
});
