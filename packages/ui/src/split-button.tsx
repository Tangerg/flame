import { ChevronDown } from "@flame/icons/react";
import { Children, useId, type ReactNode, type Ref } from "react";
import { Button, type ButtonProps } from "./button";
import { ButtonGroup } from "./button-group";
import { Dropdown } from "./dropdown";
import { Icon } from "./font-scale";

export interface SplitButtonProps extends Omit<
  ButtonProps,
  "fullWidth" | "id" | "isIconOnly" | "render"
> {
  /** `Dropdown.Item`s for the other ways. Without any it is a plain button. */
  menu: ReactNode;
  /** Names the menu and the button that opens it. */
  menuLabel: string;
  /** The button that opens the menu, for a dialog opened from there to return to. */
  menuRef?: Ref<HTMLButtonElement>;
}

/** The usual way to do something, and a menu of the others beside it. */
export function SplitButton({
  menu,
  menuLabel,
  menuRef,
  variant,
  size,
  disabled,
  ...props
}: SplitButtonProps) {
  const id = useId();
  if (Children.toArray(menu).length === 0)
    return (
      <Button {...props} variant={variant} size={size} disabled={disabled} />
    );
  return (
    <Dropdown>
      {() => (
        <>
          <ButtonGroup
            aria-labelledby={id}
            variant={variant}
            size={size}
            disabled={disabled}
          >
            <Button {...props} id={id} />
            <Button
              ref={menuRef}
              render={<Dropdown.Trigger />}
              aria-label={menuLabel}
              disabled={disabled || props.isPending}
              focusableWhenDisabled={props.focusableWhenDisabled}
              isIconOnly
            >
              <ButtonGroup.Separator />
              <Icon glyph={ChevronDown} size="xs" />
            </Button>
          </ButtonGroup>
          <Dropdown.Popover placement="bottom end" aria-label={menuLabel}>
            <Dropdown.Menu>{menu}</Dropdown.Menu>
          </Dropdown.Popover>
        </>
      )}
    </Dropdown>
  );
}
