import { Field as BaseField } from "@base-ui/react/field";
import { NumberField as BaseNumberField } from "@base-ui/react/number-field";
import { Minus, Plus } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { createContext, use, type ComponentPropsWithRef } from "react";
import { composeClassName } from "./class-name";
import { controlStyles } from "./control.styles";
import type { InputVariants } from "./field-control.styles";
import { fieldGroupStyles as field } from "./field-group.styles";
import { BASE_FIELD, FieldContext } from "./field-text";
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
  decrement: { "@layer components": { borderInlineEndWidth: 1 } },
  increment: { "@layer components": { borderInlineStartWidth: 1 } },
});

const VariantContext = createContext<InputVariants["variant"]>(undefined);

export interface NumberFieldProps
  extends ComponentPropsWithRef<typeof BaseNumberField.Root>, InputVariants {
  invalid?: boolean;
}

function NumberFieldRoot({
  className,
  disabled,
  invalid,
  fullWidth,
  variant,
  ...props
}: NumberFieldProps) {
  const fill = useFieldVariant(variant);
  return (
    <BaseField.Root
      invalid={invalid}
      disabled={disabled}
      {...stylex.props(fullWidth && field.fullWidth)}
    >
      <VariantContext value={fill}>
        <FieldContext value={BASE_FIELD}>
          <BaseNumberField.Root
            data-slot="number-field"
            disabled={disabled}
            {...props}
            className={composeClassName(
              (state) =>
                stylex.props(
                  field.root,
                  state.valid === false && field.invalidRoot,
                ).className,
              className,
            )}
          />
        </FieldContext>
      </VariantContext>
    </BaseField.Root>
  );
}

function NumberFieldGroup({
  className,
  ...props
}: ComponentPropsWithRef<typeof BaseNumberField.Group>) {
  const variant = use(VariantContext);
  return (
    <BaseNumberField.Group
      data-slot="number-field-group"
      {...props}
      className={composeClassName(
        (state) =>
          stylex.props(
            field.group,
            variant === "secondary" && field.secondary,
            state.valid === false && field.invalidGroup,
            state.disabled && controlStyles.disabled,
            controlStyles.reduceTransition,
          ).className,
        className,
      )}
    />
  );
}

function NumberFieldInput({
  className,
  ...props
}: ComponentPropsWithRef<typeof BaseNumberField.Input>) {
  return (
    <BaseNumberField.Input
      data-slot="number-field-input"
      {...props}
      className={composeClassName(
        stylex.props(field.input, styles.input).className,
        className,
      )}
    />
  );
}

function NumberFieldDecrementButton({
  className,
  children,
  ...props
}: ComponentPropsWithRef<typeof BaseNumberField.Decrement>) {
  return (
    <BaseNumberField.Decrement
      data-slot="number-field-decrement-button"
      {...props}
      className={composeClassName(
        (state) =>
          stylex.props(
            styles.step,
            styles.decrement,
            state.disabled && controlStyles.disabled,
            controlStyles.reduceTransition,
          ).className,
        className,
      )}
    >
      {children ?? <Minus size={16} aria-hidden="true" />}
    </BaseNumberField.Decrement>
  );
}

function NumberFieldIncrementButton({
  className,
  children,
  ...props
}: ComponentPropsWithRef<typeof BaseNumberField.Increment>) {
  return (
    <BaseNumberField.Increment
      data-slot="number-field-increment-button"
      {...props}
      className={composeClassName(
        (state) =>
          stylex.props(
            styles.step,
            styles.increment,
            state.disabled && controlStyles.disabled,
            controlStyles.reduceTransition,
          ).className,
        className,
      )}
    >
      {children ?? <Plus size={16} aria-hidden="true" />}
    </BaseNumberField.Increment>
  );
}

export const NumberField = Object.assign(NumberFieldRoot, {
  Root: NumberFieldRoot,
  Group: NumberFieldGroup,
  Input: NumberFieldInput,
  DecrementButton: NumberFieldDecrementButton,
  IncrementButton: NumberFieldIncrementButton,
});
