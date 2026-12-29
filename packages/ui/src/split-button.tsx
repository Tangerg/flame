import { ChevronDown } from "@flame/icons/react";
import { Children, useId, type ReactNode, type Ref } from "react";
import { Button, type ButtonProps } from "./button";
import { ButtonGroup } from "./button-group";
import { Dropdown } from "./dropdown";
import { Icon } from "./font-scale";

export type SplitButtonProps = Omit<
  ButtonProps,
  "fullWidth" | "id" | "isIconOnly" | "render"
> &
  (
    | {
        menu: ReactNode;
        menuLabel: string;
        menuRef?: Ref<HTMLButtonElement>;
        picker?: never;
      }
    | {
        menu?: never;
        menuLabel?: never;
        menuRef?: never;
        picker: { label: string; open: boolean; onOpen(): void } | undefined;
      }
  );

export function SplitButton({
  menu,
  menuLabel,
  menuRef,
  picker,
  variant,
  size,
  disabled,
  ...props
}: SplitButtonProps) {
  const id = useId();
  if (!picker && Children.toArray(menu).length === 0) {
    return (
      <Button {...props} variant={variant} size={size} disabled={disabled} />
    );
  }
  const buttons = (
    <ButtonGroup
      aria-labelledby={id}
      variant={variant}
      size={size}
      disabled={disabled}
    >
      <Button {...props} id={id} />
      <Button
        ref={menuRef}
        {...(picker
          ? {
              "aria-haspopup": "dialog" as const,
              "aria-expanded": picker.open,
              onClick: (event) => {
                event.currentTarget.focus({ preventScroll: true });
                picker.onOpen();
              },
            }
          : { render: <Dropdown.Trigger /> })}
        aria-label={picker?.label ?? menuLabel}
        disabled={disabled || props.isPending}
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
          <Dropdown.Popover placement="bottom end" aria-label={menuLabel}>
            <Dropdown.Menu>{menu}</Dropdown.Menu>
          </Dropdown.Popover>
        </>
      )}
    </Dropdown>
  );
}
