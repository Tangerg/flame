import { Ellipsis } from "@flame/icons/react";
import {
  createContext,
  use,
  useRef,
  type ReactNode,
  type Ref,
  type RefObject,
} from "react";
import { Dropdown, type DropdownItemProps } from "../basic/dropdown";
import { Icon, type IconGlyph } from "../basic/font-scale";
import { Label } from "../basic/menu-text";
import { useSharedRef } from "../shared-ref";
import { Tooltip } from "../basic/tooltip";

export interface MoreMenuProps {
  label: string;
  ref?: Ref<HTMLButtonElement>;
  disabled?: boolean;
  isPending?: boolean;
  children: ReactNode;
}

const TriggerContext = createContext<RefObject<HTMLButtonElement | null>>({
  current: null,
});

function MoreMenuRoot({
  label,
  ref,
  disabled,
  isPending,
  children,
}: MoreMenuProps) {
  const trigger = useRef<HTMLButtonElement>(null);
  return (
    <Dropdown disabled={disabled || isPending}>
      <Tooltip.Button
        ref={useSharedRef(trigger, ref)}
        aria-label={label}
        isPending={isPending}
        variant="ghost"
        size="sm"
        isIconOnly
      >
        <Icon glyph={Ellipsis} />
      </Tooltip.Button>
      <Dropdown.Popover placement="bottom end" offset={6}>
        <Dropdown.Menu aria-label={label}>
          <TriggerContext value={trigger}>{children}</TriggerContext>
        </Dropdown.Menu>
      </Dropdown.Popover>
    </Dropdown>
  );
}

function MoreMenuItem({
  icon,
  label,
  onAfterClose,
  ...item
}: {
  icon?: IconGlyph;
  label: string;
  onAfterClose?(opener: HTMLButtonElement): void;
} & Omit<DropdownItemProps, "children" | "textValue" | "onAfterClose">) {
  const trigger = use(TriggerContext);
  return (
    <Dropdown.Item
      {...item}
      textValue={label}
      onAfterClose={
        onAfterClose &&
        (() => {
          if (trigger.current) onAfterClose(trigger.current);
        })
      }
    >
      {icon && <Icon glyph={icon} size="md" />}
      <Label>{label}</Label>
    </Dropdown.Item>
  );
}

export const MoreMenu = Object.assign(MoreMenuRoot, { Item: MoreMenuItem });
