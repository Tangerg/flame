import { ChevronDown } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import type { ReactNode } from "react";
import { Button } from "./button";
import { Dropdown } from "./dropdown";
import { Icon } from "./font-scale";
import { Label } from "./menu-text";
import { color } from "./tokens.stylex";

const styles = stylex.create({
  current: {
    minWidth: 0,
    overflow: "hidden",
    whiteSpace: "nowrap",
    textOverflow: "ellipsis",
  },
  detail: {
    marginInlineStart: "auto",
    color: color.muted,
    fontVariantNumeric: "tabular-nums",
    overflowWrap: "anywhere",
  },
});

export interface ChoiceMenuOption<Value extends string> {
  value: Value;
  label: string;
  detail?: ReactNode;
}

interface ChoiceGroupProps<Value extends string> {
  label: string;
  options: readonly ChoiceMenuOption<Value>[];
  value: NoInfer<Value>;
  onValueChange(value: NoInfer<Value>): void;
}

export interface ChoiceMenuProps<
  Value extends string,
> extends ChoiceGroupProps<Value> {
  placement?: "bottom start" | "bottom end";
  isPending?: boolean;
}

function ChoiceGroup<Value extends string>({
  label,
  options,
  value,
  onValueChange,
  onAfterClose,
}: ChoiceGroupProps<Value> & { onAfterClose?(): void }) {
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
        <Dropdown.Item
          key={option.value}
          id={option.value}
          textValue={option.label}
          onAfterClose={onAfterClose}
        >
          <Label>
            <bdi>{option.label}</bdi>
          </Label>
          {option.detail != null && (
            <bdi {...stylex.props(styles.detail)}>{option.detail}</bdi>
          )}
          <Dropdown.ItemIndicator placement="end" />
        </Dropdown.Item>
      ))}
    </Dropdown.Section>
  );
}

function ChoiceMenuRoot<Value extends string>({
  isPending,
  placement = "bottom start",
  ...group
}: ChoiceMenuProps<Value>) {
  const current = group.options.find((option) => option.value === group.value);
  return (
    <Dropdown disabled={isPending}>
      <Button
        variant="ghost"
        size="sm"
        isPending={isPending}
        aria-label={current ? `${group.label}: ${current.label}` : group.label}
      >
        <bdi {...stylex.props(styles.current)}>
          {current?.label ?? group.label}
        </bdi>
        {!isPending && <Icon glyph={ChevronDown} size="sm" />}
      </Button>
      <Dropdown.Popover placement={placement} offset={6}>
        <Dropdown.Menu aria-label={group.label}>
          <ChoiceGroup {...group} />
        </Dropdown.Menu>
      </Dropdown.Popover>
    </Dropdown>
  );
}

export const ChoiceMenu = Object.assign(ChoiceMenuRoot, { Group: ChoiceGroup });
