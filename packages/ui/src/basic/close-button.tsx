import { X } from "@flame/icons/react";
import { Button as BaseButton } from "@base-ui/react/button";
import * as stylex from "@stylexjs/stylex";
import type { ComponentPropsWithRef } from "react";
import { composeClassName } from "../class-name";
import { controlStyles } from "../control.styles";
import { color, layout, motion, radius, surface } from "../tokens.stylex";
import { Icon } from "./font-scale";
import { usePressFeedback } from "./press-feedback";

const PRESSED = "scale(0.93)";

const styles = stylex.create({
  button: {
    "@layer components": {
      position: "relative",
      display: "inline-flex",
      alignItems: "center",
      justifyContent: "center",
      flexShrink: 0,
      width: layout.controlHeightXs,
      height: layout.controlHeightXs,
      borderRadius: radius.sm,
      cursor: "var(--cursor-interactive)",
      color: {
        default: color.muted,
        "@media (hover: hover)": { ":hover": color.foreground },
      },
      backgroundColor: {
        default: "transparent",
        ":active": surface.default,
        "@media (hover: hover)": { ":hover": surface.default },
      },
      transform: { ":active": PRESSED },
      transitionProperty: "transform, color, background-color",
      transitionDuration: `${motion.fast}, ${motion.color}, ${motion.color}`,
      transitionTimingFunction: `${motion.easeOut}, ${motion.easeState}, ${motion.easeState}`,
    },
  },
  pressed: {
    "@layer components": {
      transform: PRESSED,
      backgroundColor: surface.default,
    },
  },
});

export interface CloseButtonProps extends ComponentPropsWithRef<
  typeof BaseButton
> {
  "aria-label": string;
}

export function CloseButton({
  children,
  className,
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
        ({ disabled }) =>
          stylex.props(
            styles.button,
            controlStyles.ringOutside,
            press.pressed && !disabled && styles.pressed,
            disabled && controlStyles.disabled,
          ).className,
        className,
      )}
    >
      {children ?? <Icon glyph={X} />}
    </BaseButton>
  );
}
