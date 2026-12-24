import type { ReactNode } from "react";
import { ListFilter } from "@flame/icons/react";
import { Dropdown } from "./dropdown";
import { Icon } from "./font-scale";
import { Tooltip } from "./tooltip";

export interface FilterMenuProps {
  /** Names the button, with how many of its filters are on. */
  label: string;
  /** It narrows the list at the moment. */
  isActive: boolean;
  /** `FilterMenu.Choice` and `FilterMenu.Toggle`. */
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

function FilterMenuChoice<Value extends string>({
  label,
  value,
  onValueChange,
  options,
}: {
  label: string;
  value: Value;
  onValueChange(value: NoInfer<Value>): void;
  options: readonly { value: Value; label: string }[];
}) {
  return (
    <Dropdown.Section
      aria-label={label}
      selectionMode="single"
      selectedKeys={[value]}
      onSelectionChange={([key]) => {
        const chosen = options.find((option) => option.value === key);
        if (chosen) onValueChange(chosen.value);
      }}
    >
      {options.map((option) => (
        <Dropdown.Item key={option.value} id={option.value}>
          {option.label}
          <Dropdown.ItemIndicator />
        </Dropdown.Item>
      ))}
    </Dropdown.Section>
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
        <Dropdown.ItemIndicator />
      </Dropdown.Item>
    </Dropdown.Section>
  );
}

export const FilterMenu = Object.assign(FilterMenuRoot, {
  Choice: FilterMenuChoice,
  Toggle: FilterMenuToggle,
});
