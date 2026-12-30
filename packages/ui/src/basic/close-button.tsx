import { X } from "@flame/icons/react";
import { Button as BaseButton } from "@base-ui/react/button";
import type { ComponentPropsWithRef } from "react";
import { composeClassName } from "../class-name";
import { usePressFeedback } from "./press-feedback";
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
  const press = usePressFeedback(props);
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
      {children ?? <X data-slot="close-button-icon" />}
    </BaseButton>
  );
}
