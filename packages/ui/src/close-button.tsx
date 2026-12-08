import { Button as BaseButton } from "@base-ui/react/button";
import type { ComponentPropsWithRef } from "react";
import { composeClassName } from "./class-name";
import { CloseIcon } from "./icons";
import { useKeyboardPress } from "./keyboard-press";
import {
  closeButtonVariants,
  type CloseButtonVariants,
} from "./close-button.styles";

export interface CloseButtonProps
  extends ComponentPropsWithRef<typeof BaseButton>, CloseButtonVariants {
  "aria-label": string;
}

export function CloseButton({
  children,
  className,
  variant,
  type = "button",
  ...props
}: CloseButtonProps) {
  const press = useKeyboardPress(props);
  return (
    <BaseButton
      type={type}
      data-slot="close-button"
      {...props}
      {...press.events}
      className={composeClassName(
        (state) =>
          closeButtonVariants({ variant }, state.disabled, press.pressed),
        className,
      )}
    >
      {children ?? <CloseIcon data-slot="close-button-icon" />}
    </BaseButton>
  );
}
