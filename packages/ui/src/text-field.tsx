import { Field as BaseField } from "@base-ui/react/field";
import { Input as BaseInput } from "@base-ui/react/input";
import type { ComponentPropsWithRef } from "react";
import { composeClassName } from "./class-name";
import {
  fieldControlClassName,
  type InputVariants,
} from "./field-control.styles";
import { useRetainedFocus, type ControlProps } from "./retained-focus";
import { useFieldVariant } from "./surface-context";

export interface InputProps
  extends ComponentPropsWithRef<typeof BaseInput>, InputVariants {}

export function Input({
  className,
  fullWidth,
  variant,
  ...ownProps
}: InputProps) {
  const props = useRetainedFocus(ownProps);
  const resolvedVariant = useFieldVariant(variant);
  return (
    <BaseInput
      data-slot="input"
      {...props}
      className={composeClassName(
        (state) =>
          fieldControlClassName(
            { fullWidth, variant: resolvedVariant },
            condition(state, props),
          ),
        className,
      )}
    />
  );
}

export interface TextAreaProps
  extends ComponentPropsWithRef<"textarea">, InputVariants {}

export function TextArea({
  className,
  fullWidth,
  variant,
  ...ownProps
}: TextAreaProps) {
  const props = useRetainedFocus(ownProps as ControlProps);
  const resolvedVariant = useFieldVariant(variant);
  // Field.Control owns value, validity and labelling; the textarea only supplies the element.
  return (
    <BaseField.Control
      data-slot="textarea"
      {...props}
      className={composeClassName(
        (state) =>
          fieldControlClassName(
            { fullWidth, variant: resolvedVariant },
            condition(state, props),
            true,
          ),
        className,
      )}
      render={<textarea />}
    />
  );
}

// Its field marks a control disabled or invalid; one without a field says so itself.
function condition(
  state: BaseField.Control.State,
  props: Pick<ControlProps, "aria-disabled" | "aria-invalid" | "disabled">,
) {
  return {
    disabled:
      state.disabled || props.disabled || isTrue(props["aria-disabled"]),
    invalid: state.valid === false || isTrue(props["aria-invalid"]),
  };
}

function isTrue(attribute: string | boolean | undefined) {
  return attribute === true || attribute === "true";
}
