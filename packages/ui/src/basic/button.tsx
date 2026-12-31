import * as stylex from "@stylexjs/stylex";
import { use, useEffect, useState } from "react";
import { composeClassName } from "../class-name";
import { ButtonGroupContext } from "./button-group";
import { ButtonPrimitive, type ButtonPrimitiveProps } from "./button-primitive";
import { buttonClassName, type ButtonLook } from "./button.styles";
import { usePressFeedback } from "./press-feedback";
import { Spinner } from "./spinner";

// Most work ends sooner than a spinner can be read.
const SPINNER_AFTER_MS = 250;

const styles = stylex.create({
  pendingLabel: { opacity: 0 },
  pendingSpinner: { position: "absolute", inset: 0, margin: "auto" },
});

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

const isOn = (value: unknown) =>
  value === true || value === "" || value === "true";

const isCurrent = (value: ButtonPrimitiveProps["aria-current"]) =>
  !!value && value !== "false";

export interface ButtonProps extends ButtonPrimitiveProps, ButtonLook {
  "data-pressed"?: string | boolean;
}

export function Button({
  className,
  isIconOnly,
  isPending,
  size,
  variant,
  tone,
  shape,
  fullWidth,
  children,
  disabled,
  ...props
}: ButtonProps) {
  const group = use(ButtonGroupContext);
  const press = usePressFeedback(props);
  // A trigger stays pressed for as long as its popup is open, which `aria-expanded` shows.
  const held = isOn(props["data-pressed"]) && !isOn(props["aria-expanded"]);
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
      disabled={disabled || group?.isPending}
      className={composeClassName(
        (state) =>
          buttonClassName(
            { isIconOnly, size, variant, tone, shape, fullWidth },
            {
              mark: isOn(props["aria-pressed"])
                ? "on"
                : isCurrent(props["aria-current"])
                  ? "current"
                  : undefined,
              disabled: state.disabled,
              focusableWhenDisabled: props.focusableWhenDisabled,
              pending: isPending || group?.isPending,
              pressed: press.pressed || held,
              joined: group !== null,
            },
          ),
        className,
      )}
    >
      {spins && <Spinner {...stylex.props(isLabel && styles.pendingSpinner)} />}
      {spins && isLabel ? (
        <span {...stylex.props(styles.pendingLabel)}>{children}</span>
      ) : spins && isIconOnly ? null : (
        children
      )}
    </ButtonPrimitive>
  );
}
