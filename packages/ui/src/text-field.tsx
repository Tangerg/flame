import { Field as BaseField } from "@base-ui/react/field";
import { Input as BaseInput } from "@base-ui/react/input";
import {
  createContext,
  use,
  useState,
  type ComponentPropsWithRef,
} from "react";
import { composeClassName } from "./class-name";
import { BASE_FIELD, FieldContext } from "./field-text";
import { useFieldVariant } from "./surface-context";
import {
  fieldControlClassName,
  type InputVariants,
} from "./field-control.styles";
import { textFieldVariants, type TextFieldVariants } from "./textfield.styles";

type Variant = InputVariants["variant"];

const REQUIRED_FIELD = { ...BASE_FIELD, required: true };

const VariantContext = createContext<Variant>(undefined);

export interface TextFieldProps
  extends ComponentPropsWithRef<typeof BaseField.Root>, TextFieldVariants {
  variant?: Variant;
  /** Marks the label with HeroUI's required asterisk; the control still owns `required`. */
  isRequired?: boolean;
}

export function TextField({
  className,
  fullWidth,
  isRequired,
  variant,
  ...props
}: TextFieldProps) {
  return (
    <VariantContext value={variant}>
      <FieldContext value={isRequired ? REQUIRED_FIELD : BASE_FIELD}>
        <BaseField.Root
          data-slot="textfield"
          data-required={isRequired ? "" : undefined}
          {...props}
          className={composeClassName(
            (state) =>
              textFieldVariants(
                { fullWidth },
                state.valid === false ||
                  props.invalid ||
                  invalidMark(props["aria-invalid"]) !== undefined,
              ),
            className,
          )}
        />
      </FieldContext>
    </VariantContext>
  );
}

export interface InputProps
  extends ComponentPropsWithRef<typeof BaseInput>, InputVariants {}

type ControlProps = ComponentPropsWithRef<typeof BaseField.Control>;

// Like `ButtonPrimitive`: a field disabled under the user's focus, usually by
// the command it submitted, keeps that focus for a command that is refused.
function useRetainedFocus<Props extends ControlProps>({
  disabled,
  readOnly,
  onFocus,
  onBlur,
  ...props
}: Props) {
  const [focused, setFocused] = useState(false);
  const retained = disabled && focused;
  return {
    ...props,
    disabled: disabled && !focused,
    readOnly: readOnly || retained,
    "aria-disabled": retained || props["aria-disabled"],
    onFocus(event: Parameters<NonNullable<typeof onFocus>>[0]) {
      setFocused(true);
      onFocus?.(event);
    },
    onBlur(event: Parameters<NonNullable<typeof onBlur>>[0]) {
      setFocused(false);
      onBlur?.(event);
    },
  };
}

export function Input({
  className,
  fullWidth,
  variant,
  ...ownProps
}: InputProps) {
  const resolvedVariant = useFieldVariant(variant ?? use(VariantContext));
  const props = useRetainedFocus(ownProps);
  return (
    <BaseInput
      data-slot="input"
      data-invalid={invalidMark(props["aria-invalid"])}
      {...props}
      className={composeClassName(
        (state) =>
          fieldControlClassName(
            { fullWidth, variant: resolvedVariant },
            {
              disabled:
                state.disabled ||
                props.disabled ||
                props["aria-disabled"] === true ||
                props["aria-disabled"] === "true",
              invalid:
                state.valid === false ||
                invalidMark(props["aria-invalid"]) !== undefined,
            },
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
  const resolvedVariant = useFieldVariant(variant ?? use(VariantContext));
  const props = useRetainedFocus(ownProps as ControlProps);
  // Field.Control owns value, validity and labelling; the textarea only supplies the element.
  return (
    <BaseField.Control
      data-slot="textarea"
      data-invalid={invalidMark(props["aria-invalid"])}
      {...props}
      className={composeClassName(
        (state) =>
          fieldControlClassName(
            { fullWidth, variant: resolvedVariant },
            {
              disabled:
                state.disabled ||
                props.disabled ||
                props["aria-disabled"] === true ||
                props["aria-disabled"] === "true",
              invalid:
                state.valid === false ||
                invalidMark(props["aria-invalid"]) !== undefined,
            },
            true,
          ),
        className,
      )}
      render={<textarea />}
    />
  );
}

// Base UI marks a control invalid inside an invalid Field; a standalone control states it itself.
function invalidMark(invalid: ComponentPropsWithRef<"input">["aria-invalid"]) {
  return invalid === true || invalid === "true" ? "" : undefined;
}
