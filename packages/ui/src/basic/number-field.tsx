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
    FieldProps {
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
      controlStyles.ringInside,
      last && styles.last,
      disabled && controlStyles.disabled,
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
        {...(inputValue !== undefined && { value: inputValue })}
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
