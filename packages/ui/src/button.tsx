import { use } from "react";
import { composeClassName } from "./class-name";
import { ButtonGroupContext, BUTTON_GROUP_CHILD } from "./button-group";
import { ButtonPrimitive, type ButtonPrimitiveProps } from "./button-primitive";
import { usePressFeedback } from "./press-feedback";
import { Spinner } from "./spinner";
import {
  buttonClassName,
  buttonVariants,
  pendingLabel,
  pendingSpinner,
  type ButtonVariants,
} from "./button.styles";

export { buttonVariants, type ButtonVariants };

export interface ButtonProps extends ButtonPrimitiveProps, ButtonVariants {
  [BUTTON_GROUP_CHILD]?: boolean;
  "data-pressed"?: string | boolean;
}

export function Button({
  className,
  fullWidth,
  isIconOnly,
  isPending,
  size,
  variant,
  children,
  disabled,
  [BUTTON_GROUP_CHILD]: inGroup,
  ...props
}: ButtonProps) {
  const group = use(ButtonGroupContext);
  const context = inGroup ? group : undefined;
  const press = usePressFeedback(props);
  const triggerPressed = props["data-pressed"];
  const expanded = props["aria-expanded"];
  const replaceLabel = isPending && !isIconOnly && typeof children === "string";
  return (
    <ButtonPrimitive
      {...props}
      {...press.events}
      data-control={undefined}
      data-slot="button"
      isPending={isPending}
      disabled={disabled ?? context?.disabled}
      className={composeClassName(
        (state) =>
          buttonClassName(
            {
              fullWidth: fullWidth ?? context?.fullWidth,
              isIconOnly,
              size: size ?? context?.size,
              variant: variant ?? context?.variant,
            },
            {
              disabled: state.disabled,
              pending: isPending,
              pressed:
                !state.disabled &&
                (press.pressed ||
                  (expanded !== true &&
                    expanded !== "true" &&
                    (triggerPressed === true ||
                      triggerPressed === "" ||
                      triggerPressed === "true"))),
              orientation: context?.orientation,
            },
          ),
        className,
      )}
    >
      {isPending && (
        <Spinner
          color="current"
          size="sm"
          {...(replaceLabel && pendingSpinner)}
        />
      )}
      {replaceLabel ? (
        <span {...pendingLabel}>{children}</span>
      ) : isPending && isIconOnly ? null : (
        children
      )}
    </ButtonPrimitive>
  );
}
