import { NumberField as BaseNumberField } from "@base-ui/react/number-field";
import { Minus, Plus } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import {
  useEffectEvent,
  useLayoutEffect,
  type ComponentPropsWithRef,
} from "react";
import { composeClassName } from "./class-name";
import { controlStyles } from "./control.styles";
import type { InputVariants } from "./field-control.styles";
import { fieldGroupStyles as field } from "./field-group.styles";
import { useFieldVariant } from "./surface-context";

const styles = stylex.create({
  input: {
    "@layer components": {
      textAlign: "center",
      fontVariantNumeric: "tabular-nums",
    },
  },
  step: {
    "@layer components": {
      display: "inline-flex",
      justifyContent: "center",
      alignItems: "center",
      height: "100%",
      flexShrink: 0,
      width: "max(var(--control-target-min, 0px), 2.5rem)",
      borderColor:
        "color-mix(in srgb, var(--field-placeholder) 15%, transparent)",
      borderStyle: "solid",
      color: "inherit",
      backgroundColor: {
        default: "transparent",
        "@media (hover: hover)": {
          ":hover": "color-mix(in srgb, currentColor 5%, transparent)",
        },
        ":active": "color-mix(in srgb, currentColor 10%, transparent)",
      },
      outlineOffset: -2,
      transition: "background-color 150ms var(--ease-out)",
    },
  },
  decrease: { "@layer components": { borderInlineEndWidth: 1 } },
  increase: { "@layer components": { borderInlineStartWidth: 1 } },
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
  onValueChange(value: number | null): void;
  onInputValueChange?(text: string): void;
  decreaseLabel: string;
  increaseLabel: string;
}

function NumberInput({
  onInputValueChange,
  ...input
}: ComponentPropsWithRef<"input"> &
  Pick<NumberFieldProps, "onInputValueChange">) {
  const report = useEffectEvent((text: string) => onInputValueChange?.(text));
  useLayoutEffect(() => {
    report(String(input.value ?? ""));
  }, [input.value]);
  return <input {...input} />;
}

const stepClass =
  (side: "decrease" | "increase") =>
  ({ disabled }: { disabled: boolean }) =>
    stylex.props(
      styles.step,
      styles[side],
      disabled && controlStyles.disabled,
      controlStyles.reduceTransition,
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
  onValueChange,
  onInputValueChange,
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
      <BaseNumberField.Decrement
        aria-label={decreaseLabel}
        className={stepClass("decrease")}
      >
        <Minus size={16} aria-hidden="true" />
      </BaseNumberField.Decrement>
      <BaseNumberField.Input
        {...props}
        render={
          onInputValueChange && (
            <NumberInput onInputValueChange={onInputValueChange} />
          )
        }
        {...stylex.props(field.input, styles.input)}
      />
      <BaseNumberField.Increment
        aria-label={increaseLabel}
        className={stepClass("increase")}
      >
        <Plus size={16} aria-hidden="true" />
      </BaseNumberField.Increment>
    </BaseNumberField.Root>
  );
}
