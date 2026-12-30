import { Field as BaseField } from "@base-ui/react/field";
import { Input as BaseInput } from "@base-ui/react/input";
import type { ComponentPropsWithRef, CSSProperties } from "react";
import { composeClassName } from "../class-name";
import {
  fieldControlClassName,
  type InputVariants,
} from "./field-control.styles";
import { useRetainedFocus, type ControlProps } from "./retained-focus";
import { useFieldVariant } from "../surface-context";

const exactText = {
  autoCapitalize: "none",
  autoComplete: "off",
  autoCorrect: "off",
  spellCheck: false,
  dir: "ltr",
} as const;

export interface InputProps
  extends ComponentPropsWithRef<typeof BaseInput>, InputVariants {}

export function Input({
  className,
  fullWidth,
  literal,
  variant,
  ...ownProps
}: InputProps) {
  const props = useRetainedFocus(ownProps);
  const resolvedVariant = useFieldVariant(variant);
  return (
    <BaseInput
      data-slot="input"
      {...(literal && exactText)}
      {...props}
      className={composeClassName(
        (state) =>
          fieldControlClassName(
            { fullWidth, literal, variant: resolvedVariant },
            conditionOf(state, props),
          ),
        className,
      )}
    />
  );
}

export interface TextAreaProps
  extends ComponentPropsWithRef<"textarea">, InputVariants {
  /** Its least height. It grows with its text from there. */
  rows?: number;
}

export function TextArea({
  className,
  fullWidth,
  literal,
  rows = 2,
  style,
  variant,
  ...ownProps
}: TextAreaProps) {
  const props = useRetainedFocus(ownProps as ControlProps);
  const resolvedVariant = useFieldVariant(variant);
  // Field.Control owns value, validity and labelling; the textarea only supplies the element.
  return (
    <BaseField.Control
      data-slot="textarea"
      {...(literal && exactText)}
      {...props}
      style={{ ...style, "--field-rows": rows } as CSSProperties}
      className={composeClassName(
        (state) =>
          fieldControlClassName(
            { fullWidth, literal, variant: resolvedVariant },
            conditionOf(state, props),
            rows,
          ),
        className,
      )}
      render={<textarea rows={rows} />}
    />
  );
}

/**
 * Its field marks a control disabled or invalid; one without a field says so itself.
 */
export function conditionOf(
  state: Pick<BaseField.Control.State, "disabled" | "valid">,
  props: Pick<
    ControlProps,
    "aria-disabled" | "aria-invalid" | "disabled" | "readOnly"
  >,
) {
  return {
    disabled:
      state.disabled || props.disabled || isTrue(props["aria-disabled"]),
    invalid: state.valid === false || isTrue(props["aria-invalid"]),
    readOnly: props.readOnly,
  };
}

function isTrue(attribute: string | boolean | undefined) {
  return attribute === true || attribute === "true";
}
