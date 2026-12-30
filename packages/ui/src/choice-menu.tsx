import { Menu as BaseMenu } from "@base-ui/react/menu";
import { ChevronDown } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { useRef, type ReactElement, type ReactNode } from "react";
import { Button } from "./button";
import { Dropdown } from "./dropdown";
import { Icon, type IconGlyph } from "./font-scale";
import { Label } from "./menu-text";
import type { Placement } from "./overlay-placement";
import { color } from "./tokens.stylex";
import { vocab } from "./vocabulary";

const styles = stylex.create({
  picker: { width: "min(20rem, calc(100svw - 2rem))" },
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
  content?: ReactNode;
  title?: string;
  detail?: ReactNode;
}

interface ChoiceGroupProps<Value extends string> {
  label: string;
  options: readonly ChoiceMenuOption<Value>[];
  value: NoInfer<Value> | undefined;
  onValueChange(value: NoInfer<Value>): void;
  icon?: IconGlyph;
  onAfterClose?(): void;
}

export interface ChoiceMenuProps<
  Value extends string,
> extends ChoiceGroupProps<Value> {
  placement?: Placement;
  trigger?: ReactElement;
  isPending?: boolean;
  loadingLabel?: string;
  action?: { label: string; icon: IconGlyph; disabled?: boolean } & (
    { onChoose(): void; onOpen?: never } | { onOpen(): void; onChoose?: never }
  );
}

function ChoiceGroup<Value extends string>({
  label,
  options,
  value,
  icon,
  onValueChange,
  onAfterClose,
}: ChoiceGroupProps<Value>) {
  if (options.length === 0) return null;
  return (
    <Dropdown.Section
      aria-label={label}
      selectionMode="single"
      selectedKeys={value === undefined ? [] : [value]}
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
          title={option.title}
          onAfterClose={onAfterClose}
        >
          {icon && <Icon glyph={icon} {...stylex.props(vocab.muted)} />}
          <Label>{option.content ?? <bdi>{option.label}</bdi>}</Label>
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
  trigger,
  loadingLabel,
  action,
  ...group
}: ChoiceMenuProps<Value>) {
  const opener = useRef<HTMLButtonElement>(null);
  const current = group.options.find((option) => option.value === group.value);
  return (
    <Dropdown disabled={isPending}>
      {trigger ? (
        <BaseMenu.Trigger ref={opener} render={trigger} />
      ) : (
        <Button
          ref={opener}
          variant="ghost"
          size="sm"
          isPending={isPending}
          aria-label={
            current ? `${group.label}: ${current.label}` : group.label
          }
        >
          <bdi {...stylex.props(styles.current)}>
            {current?.label ?? group.label}
          </bdi>
          {!isPending && <Icon glyph={ChevronDown} size="sm" />}
        </Button>
      )}
      <Dropdown.Popover
        placement={placement}
        offset={6}
        aria-label={group.label}
        {...stylex.props(action && styles.picker)}
      >
        <Dropdown.Menu>
          {loadingLabel ? (
            <Dropdown.Item disabled>
              {group.icon && (
                <Icon glyph={group.icon} {...stylex.props(vocab.faint)} />
              )}
              <Label>{loadingLabel}</Label>
            </Dropdown.Item>
          ) : (
            <ChoiceGroup {...group} />
          )}
          {action && (
            <Dropdown.Item
              textValue={action.label}
              disabled={action.disabled}
              aria-haspopup={action.onOpen ? "dialog" : undefined}
              onAfterClose={() => {
                if (action.onOpen || !group.onAfterClose) {
                  opener.current?.focus({ preventScroll: true });
                }
                if (action.onOpen) return action.onOpen();
                action.onChoose();
                group.onAfterClose?.();
              }}
            >
              <Icon glyph={action.icon} {...stylex.props(vocab.muted)} />
              <Label>{action.label}</Label>
            </Dropdown.Item>
          )}
        </Dropdown.Menu>
      </Dropdown.Popover>
    </Dropdown>
  );
}

export const ChoiceMenu = Object.assign(ChoiceMenuRoot, { Group: ChoiceGroup });
