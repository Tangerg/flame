import { Field as BaseField } from "@base-ui/react/field";
import { Input as BaseInput } from "@base-ui/react/input";
import { createContext, use, type ComponentPropsWithRef } from "react";
import { composeClassName } from "./class-name";
import { BASE_FIELD, FieldContext } from "./field-text";
import { useFieldVariant } from "./surface-context";
import {
  inputVariants,
  type InputVariants,
} from "./styles/components/input.styles";
import {
  textAreaVariants,
  type TextAreaVariants,
} from "./styles/components/textarea.styles";
import {
  textFieldVariants,
  type TextFieldVariants,
} from "./styles/components/textfield.styles";

type Variant = InputVariants["variant"];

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
      <FieldContext value={BASE_FIELD}>
        <BaseField.Root
          data-slot="textfield"
          data-required={isRequired ? "" : undefined}
          {...props}
          className={composeClassName(
            textFieldVariants({ fullWidth }),
            className,
          )}
        />
      </FieldContext>
    </VariantContext>
  );
}

export interface InputProps
  extends ComponentPropsWithRef<typeof BaseInput>, InputVariants {}

export function Input({ className, fullWidth, variant, ...props }: InputProps) {
  const resolvedVariant = useFieldVariant(variant ?? use(VariantContext));
  return (
    <BaseInput
      data-slot="input"
      data-invalid={invalidMark(props["aria-invalid"])}
      {...props}
      className={composeClassName(
        inputVariants({ fullWidth, variant: resolvedVariant }),
        className,
      )}
    />
  );
}

export interface TextAreaProps
  extends ComponentPropsWithRef<"textarea">, TextAreaVariants {}

export function TextArea({
  className,
  fullWidth,
  variant,
  ...props
}: TextAreaProps) {
  const resolvedVariant = useFieldVariant(variant ?? use(VariantContext));
  // Field.Control owns value, validity and labelling; the textarea only supplies the element.
  return (
    <BaseField.Control
      data-slot="textarea"
      data-invalid={invalidMark(props["aria-invalid"])}
      {...(props as ComponentPropsWithRef<typeof BaseField.Control>)}
      className={textAreaVariants({
        fullWidth,
        variant: resolvedVariant,
        className,
      })}
      render={<textarea />}
    />
  );
}

// Base UI marks a control invalid inside an invalid Field; a standalone control states it itself.
function invalidMark(invalid: ComponentPropsWithRef<"input">["aria-invalid"]) {
  return invalid === true || invalid === "true" ? "" : undefined;
}
