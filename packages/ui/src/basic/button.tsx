import { use, useEffect, useState } from "react";
import { composeClassName } from "../class-name";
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

// Most work ends sooner than a spinner can be read.
const SPINNER_AFTER_MS = 250;

function useLate(isPending: boolean | undefined): boolean {
  const [isLate, setLate] = useState(false);
  useEffect(() => {
    if (!isPending) return;
    const timer = setTimeout(() => setLate(true), SPINNER_AFTER_MS);
    return () => {
      clearTimeout(timer);
      setLate(false);
    };
  }, [isPending]);
  return !!isPending && isLate;
}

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
  const isLate = useLate(isPending);
  const isLabel = !isIconOnly && typeof children === "string";
  // A spinner beside other content comes at once, because it takes room of its own.
  const spins = isIconOnly || isLabel ? isLate : isPending;
  return (
    <ButtonPrimitive
      {...props}
      {...press.events}
      data-control={undefined}
      data-slot="button"
      isPending={isPending}
      disabled={disabled ?? (context?.disabled || context?.isPending)}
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
              focusableWhenDisabled: props.focusableWhenDisabled,
              pending: isPending || context?.isPending,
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
      {spins && (
        <Spinner color="current" size="sm" {...(isLabel && pendingSpinner)} />
      )}
      {spins && isLabel ? (
        <span {...pendingLabel}>{children}</span>
      ) : spins && isIconOnly ? null : (
        children
      )}
    </ButtonPrimitive>
  );
}
