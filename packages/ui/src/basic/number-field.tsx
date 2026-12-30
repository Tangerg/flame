import { NumberField as BaseNumberField } from "@base-ui/react/number-field";
import { Minus, Plus } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import type { ComponentPropsWithRef } from "react";
import { composeClassName } from "../class-name";
import { controlStyles } from "../control.styles";
import type { InputVariants } from "./field-control.styles";
import { fieldGroupStyles as field } from "./field-group.styles";
import { useFieldVariant } from "../surface-context";

const styles = stylex.create({
  input: {
    "@layer components": {
      paddingInlineEnd: "0.25rem",
      fontVariantNumeric: "tabular-nums",
    },
  },
  step: {
    "@layer components": {
      display: "inline-flex",
      justifyContent: "center",
      alignItems: "center",
      height: "calc(100% - 0.5rem)",
      flexShrink: 0,
      width: "max(var(--control-target-min, 0px), 1.75rem)",
      borderWidth: 0,
      borderRadius: "calc(var(--field-radius) - 0.25rem)",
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
      outlineOffset: -2,
      transition:
        "background-color 150ms var(--ease-out), color 150ms var(--ease-out)",
    },
  },
  last: { "@layer components": { marginInlineEnd: "0.25rem" } },
});

type FieldProps = Pick<
  BaseNumberField.Root.Props,
  | "allowOutOfRange"
  | "className"
  | "disabled"
  | "format"
  | "locale"
  | "max"
  | "min"
  | "required"
  | "smallStep"
  | "snapOnStep"
  | "step"
  | "style"
>;

export interface NumberFieldProps
  extends
    Omit<
      ComponentPropsWithRef<typeof BaseNumberField.Input>,
      keyof FieldProps | "defaultValue" | "render" | "value"
    >,
    FieldProps,
    Pick<InputVariants, "variant"> {
  value: number | null;
  inputValue?: string;
  onValueChange(value: number | null): void;
  decreaseLabel: string;
  increaseLabel: string;
}

const stepClass =
  (last?: boolean) =>
  ({ disabled }: { disabled: boolean }) =>
    stylex.props(
      styles.step,
      last && styles.last,
      disabled && controlStyles.disabled,
      controlStyles.reduceTransition,
    ).className;

/** `className` and `style` place the whole field; everything else is the input's. */
export function NumberField({
  inputValue,
  allowOutOfRange,
  className,
  decreaseLabel,
  disabled,
  format,
  increaseLabel,
  locale,
  max,
  min,
  onValueChange,
  required,
  smallStep,
  snapOnStep,
  step,
  style,
  value,
  variant,
  ...props
}: NumberFieldProps) {
  const fill = useFieldVariant(variant);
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
            field.group,
            fill === "secondary" && field.secondary,
            state.valid === false && field.invalidGroup,
            state.disabled && controlStyles.disabled,
            controlStyles.reduceTransition,
          ).className,
        className,
      )}
    >
      <BaseNumberField.Input
        {...props}
        {...(inputValue !== undefined && { value: inputValue })}
        {...stylex.props(field.input, styles.input)}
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
