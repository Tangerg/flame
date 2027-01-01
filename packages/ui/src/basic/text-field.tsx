import { Field as BaseField } from "@base-ui/react/field";
import { Input as BaseInput } from "@base-ui/react/input";
import { use, type ComponentPropsWithRef, type CSSProperties } from "react";
import { composeClassName } from "../class-name";
import { fieldControlClassName, type InputLayout } from "./text-field.styles";
import { useRetainedFocus, type ControlProps } from "./retained-focus";
import { SurfaceContext } from "../surface-context";

/** Keeps the browser from changing or completing what is written. */
export const exactText = {
  autoCapitalize: "none",
  autoComplete: "off",
  autoCorrect: "off",
  spellCheck: false,
  dir: "ltr",
} as const;

export interface InputProps
  extends ComponentPropsWithRef<"input">, InputLayout {}

export function Input({
  className,
  face,
  fullWidth,
  hang,
  literal,
  numeric,
  ...ownProps
}: InputProps) {
  const props = useRetainedFocus(ownProps);
  const raised = use(SurfaceContext);
  return (
    <BaseInput
      data-slot="input"
      {...(literal && exactText)}
      {...props}
      className={composeClassName(
        (state) =>
          fieldControlClassName(
            { face, fullWidth, hang, literal, numeric },
            { raised, ...conditionOf(state, props) },
          ),
        className,
      )}
    />
  );
}

export interface TextAreaProps
  extends ComponentPropsWithRef<"textarea">, Omit<InputLayout, "numeric"> {
  /** Its least height. It grows with its text from there. */
  rows?: number;
}

export function TextArea({
  className,
  face,
  fullWidth,
  hang,
  literal,
  rows = 2,
  style,
  ...ownProps
}: TextAreaProps) {
  const props = useRetainedFocus(ownProps as ControlProps);
  const raised = use(SurfaceContext);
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
            { face, fullWidth, hang, literal },
            { raised, ...conditionOf(state, props) },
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
  state: { disabled: boolean; valid: boolean | null },
  props: Pick<
    ComponentPropsWithRef<"input">,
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
