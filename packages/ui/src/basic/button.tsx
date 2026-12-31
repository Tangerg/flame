import * as stylex from "@stylexjs/stylex";
import { use } from "react";
import { composeClassName } from "../class-name";
import { ButtonGroupContext } from "./button-group";
import { ButtonPrimitive, type ButtonPrimitiveProps } from "./button-primitive";
import { buttonClassName, type ButtonLook } from "./button.styles";
import { usePressFeedback } from "./press-feedback";
import { Spinner } from "./spinner";
import { motion } from "../tokens.stylex";

const leave = stylex.keyframes({ to: { opacity: 0 } });

const styles = stylex.create({
  // Its place is kept, for the spinner that comes over it.
  replaced: {
    display: "inline-flex",
    animationName: leave,
    animationDuration: motion.instant,
    animationDelay: motion.wait,
    animationFillMode: "forwards",
  },
  spinner: { position: "absolute", inset: 0, margin: "auto" },
});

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
  // Beside other content a spinner takes room of its own, so it comes at once.
  const replaces = isIconOnly || typeof children === "string";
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
      {isPending && (
        <Spinner
          isDelayed={replaces}
          {...stylex.props(replaces && styles.spinner)}
        />
      )}
      {isPending && replaces ? (
        <span {...stylex.props(styles.replaced)}>{children}</span>
      ) : (
        children
      )}
    </ButtonPrimitive>
  );
}
