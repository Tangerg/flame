import { Ellipsis } from "@flame/icons/react";
import {
  createContext,
  use,
  useImperativeHandle,
  useRef,
  type ReactNode,
  type Ref,
  type RefObject,
} from "react";
import { Dropdown, type DropdownItemProps } from "./dropdown";
import { Icon, type IconGlyph } from "./font-scale";
import { Label } from "./menu-text";
import { Tooltip } from "./tooltip";

export interface MoreMenuProps {
  label: string;
  ref?: Ref<HTMLButtonElement>;
  children: ReactNode;
}

const TriggerContext = createContext<RefObject<HTMLButtonElement | null>>({
  current: null,
});

function MoreMenuRoot({ label, ref, children }: MoreMenuProps) {
  const trigger = useRef<HTMLButtonElement>(null);
  useImperativeHandle(ref, () => trigger.current!, []);
  return (
    <Dropdown>
      <Tooltip.Button
        ref={trigger}
        aria-label={label}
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
