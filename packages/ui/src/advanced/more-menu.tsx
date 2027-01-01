import { Ellipsis } from "@flame/icons/react";
import {
  createContext,
  use,
  type ReactNode,
  type Ref,
  type RefObject,
} from "react";
import { Dropdown, type DropdownItemProps } from "../basic/dropdown";
import { useChoiceFocus, type ChoiceOrigin } from "./choice-focus";
import { Icon, type IconGlyph } from "../basic/font-scale";
import { useSharedRef } from "../shared-ref";
import { Tooltip } from "../basic/tooltip";

export interface MoreMenuProps {
  label: string;
  /** Tells what the commands are about, instead of three dots for the rest. */
  icon?: IconGlyph;
  /** What gets the caret back if the pointer took it from there. */
  origin?: ChoiceOrigin;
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
  icon = Ellipsis,
  origin,
  ref,
  disabled,
  isPending,
  children,
}: MoreMenuProps) {
  const { trigger, popupRef, onOpenChange, finalFocus } =
    useChoiceFocus(origin);
  const { ref: triggerRef, ...presses } = trigger;
  return (
    <Dropdown disabled={disabled || isPending} onOpenChange={onOpenChange}>
      <Tooltip.Button
        {...presses}
        ref={useSharedRef(triggerRef, ref)}
        aria-label={label}
        isPending={isPending}
        variant="ghost"
        size="sm"
        isIconOnly
      >
        <Icon glyph={icon} />
      </Tooltip.Button>
      <Dropdown.Popover
        ref={popupRef}
        placement="bottom end"
        finalFocus={finalFocus}
      >
        <Dropdown.Menu aria-label={label}>
          <TriggerContext value={triggerRef}>{children}</TriggerContext>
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
      {label}
    </Dropdown.Item>
  );
}

export const MoreMenu = Object.assign(MoreMenuRoot, { Item: MoreMenuItem });
