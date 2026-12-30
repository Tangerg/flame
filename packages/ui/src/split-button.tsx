import { Menu as BaseMenu } from "@base-ui/react/menu";
import { ChevronDown } from "@flame/icons/react";
import { Children, useId, useRef, type ReactNode, type Ref } from "react";
import { Button, type ButtonProps } from "./button";
import { ButtonGroup } from "./button-group";
import { Dropdown } from "./dropdown";
import { Icon } from "./font-scale";
import type { Placement } from "./overlay-placement";
import { useSharedRef } from "./shared-ref";

export type SplitButtonProps = Omit<
  ButtonProps,
  "fullWidth" | "id" | "isIconOnly" | "isPending" | "render"
> &
  (
    | {
        menu: ReactNode;
        menuLabel: string;
        menuRef?: Ref<HTMLButtonElement>;
        menuPlacement?: Placement;
        pending?: "primary" | "menu";
        picker?: never;
      }
    | {
        menu?: never;
        menuLabel?: never;
        menuRef?: never;
        menuPlacement?: never;
        pending?: "primary";
        picker: { label: string; open: boolean; onOpen(): void } | undefined;
      }
  );

export function SplitButton({
  menu,
  menuLabel,
  menuRef,
  menuPlacement = "bottom end",
  picker,
  pending,
  variant,
  size,
  disabled,
  ...props
}: SplitButtonProps) {
  const id = useId();
  const trigger = useRef<HTMLButtonElement>(null);
  const popup = useRef<HTMLDivElement>(null);
  const ref = useSharedRef(trigger, menuRef);
  if (!picker && Children.toArray(menu).length === 0) {
    return (
      <Button
        {...props}
        variant={variant}
        size={size}
        disabled={disabled}
        isPending={!!pending}
      />
    );
  }
  const buttons = (
    <ButtonGroup
      aria-labelledby={id}
      variant={variant}
      size={size}
      disabled={disabled}
      isPending={!!pending}
    >
      <Button {...props} id={id} isPending={pending === "primary"} />
      <Button
        ref={ref}
        {...(picker
          ? {
              "aria-haspopup": "dialog" as const,
              "aria-expanded": picker.open,
              onClick: (event) => {
                event.currentTarget.focus({ preventScroll: true });
                picker.onOpen();
              },
            }
          : { render: <BaseMenu.Trigger /> })}
        aria-label={picker?.label ?? menuLabel}
        isPending={pending === "menu"}
        focusableWhenDisabled={props.focusableWhenDisabled}
        isIconOnly
      >
        <ButtonGroup.Separator />
        <Icon glyph={ChevronDown} size="xs" />
      </Button>
    </ButtonGroup>
  );
  if (picker) return buttons;
  return (
    <Dropdown>
      {() => (
        <>
          {buttons}
          <Dropdown.Popover
            ref={popup}
            placement={menuPlacement}
            aria-label={menuLabel}
            finalFocus={() => {
              const button = trigger.current;
              if (!button) return false;
              const doc = button.ownerDocument;
              return doc.activeElement === doc.body ||
                popup.current?.contains(doc.activeElement)
                ? button
                : false;
            }}
          >
            <Dropdown.Menu>{menu}</Dropdown.Menu>
          </Dropdown.Popover>
        </>
      )}
    </Dropdown>
  );
}
