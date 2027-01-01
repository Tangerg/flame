import { NumberField as BaseNumberField } from "@base-ui/react/number-field";
import { Minus, Plus } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { use, type ComponentPropsWithRef } from "react";
import { composeClassName } from "../class-name";
import { controlStyles } from "../control.styles";
import { fieldGroup, groupInput } from "./field-group.styles";
import { SurfaceContext } from "../surface-context";
import { motion, space } from "../tokens.stylex";

const styles = stylex.create({
  input: {
    "@layer components": {
      paddingInlineEnd: space.s1,
      fontVariantNumeric: "tabular-nums",
    },
  },
  step: {
    "@layer components": {
      display: "inline-flex",
      justifyContent: "center",
      alignItems: "center",
      height: `calc(100% - 2 * ${space.s1})`,
      flexShrink: 0,
      width: `max(var(--control-target-min), ${space.s7})`,
      borderRadius: `calc(var(--field-radius) - ${space.s1})`,
      color: {
        default: "var(--muted)",
        "@media (hover: hover)": { ":hover": "inherit" },
      },
      backgroundColor: {
        default: "transparent",
        "@media (hover: hover)": {
          ":hover": "color-mix(in srgb, currentColor 7%, transparent)",
        },
        ":active": "color-mix(in srgb, currentColor 12%, transparent)",
      },
      transitionProperty: "background-color, color",
      transitionDuration: motion.color,
      transitionTimingFunction: motion.easeState,
    },
  },
  last: { "@layer components": { marginInlineEnd: space.s1 } },
});

export interface NumberFieldProps extends Omit<
  ComponentPropsWithRef<"input">,
  | "children"
  | "defaultValue"
  | "max"
  | "min"
  | "onChange"
  | "step"
  | "type"
  | "value"
> {
  value: number | null;
  onValueChange(value: number | null): void;
  /**
   * What is typed, for a caller that reads it in its own way. `onValueChange`
   * then tells only what the buttons and the arrow keys choose.
   */
  text?: string;
  onTextChange?(text: string): void;
  min?: number;
  max?: number;
  /** Takes what is typed beyond them, for a caller that says what is wrong. */
  allowOutOfRange?: boolean;
  step?: number;
  smallStep?: number;
  /** Steps to the next whole step, wherever the value stands. */
  snapOnStep?: boolean;
  format?: Intl.NumberFormatOptions;
  locale?: Intl.LocalesArgument;
  decreaseLabel: string;
  increaseLabel: string;
}

const stepClass =
  (last?: boolean) =>
  ({ disabled }: { disabled: boolean }) =>
    stylex.props(
      styles.step,
      controlStyles.ringInside,
      last && styles.last,
      disabled && controlStyles.disabled,
    ).className;

/** `className` and `style` place the whole field; everything else is the input's. */
export function NumberField({
  allowOutOfRange,
  className,
  decreaseLabel,
  disabled,
  format,
  increaseLabel,
  locale,
  max,
  min,
  onKeyDown,
  onTextChange,
  onValueChange,
  required,
  smallStep,
  snapOnStep,
  step,
  style,
  text,
  value,
  ...props
}: NumberFieldProps) {
  const raised = use(SurfaceContext);
  return (
    <BaseNumberField.Root
      data-slot="number-field"
      allowOutOfRange={allowOutOfRange}
      disabled={disabled}
      format={format}
      locale={locale}
      max={max}
      min={min}
      onValueChange={(next) => onValueChange(next)}
      required={required}
      smallStep={smallStep}
      snapOnStep={snapOnStep}
      step={step}
      style={style}
      value={value}
      className={composeClassName(
        (state) =>
          stylex.props(
            fieldGroup({
              raised,
              invalid: state.valid === false,
              disabled: state.disabled,
            }),
          ).className,
        className,
      )}
    >
      <BaseNumberField.Input
        {...props}
        {...(text !== undefined && { value: text })}
        {...(onTextChange && {
          onPaste: (event) => event.preventBaseUIHandler(),
          onChange(event) {
            event.preventBaseUIHandler();
            onTextChange(event.currentTarget.value);
          },
        })}
        onKeyDown={(event) => {
          onKeyDown?.(event);
          if (onTextChange && event.key.length === 1) {
            event.preventBaseUIHandler();
          }
        }}
        {...stylex.props(groupInput, styles.input)}
      />
      <BaseNumberField.Decrement
        aria-label={decreaseLabel}
        className={stepClass()}
      >
        <Minus size={14} aria-hidden="true" />
      </BaseNumberField.Decrement>
      <BaseNumberField.Increment
        aria-label={increaseLabel}
        className={stepClass(true)}
      >
        <Plus size={14} aria-hidden="true" />
      </BaseNumberField.Increment>
    </BaseNumberField.Root>
  );
}
