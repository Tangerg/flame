import { Checkbox } from "@base-ui/react/checkbox";
import { CheckboxGroup } from "@base-ui/react/checkbox-group";
import { Radio } from "@base-ui/react/radio";
import { RadioGroup } from "@base-ui/react/radio-group";
import type { BaseUIEvent } from "@base-ui/react/types";
import type { KeyboardEvent, Ref } from "react";
import { ButtonPrimitive } from "./button-primitive";
import { FieldOption } from "./field";
import { isSubmitKey } from "../form-attempt";

/** A name of its own wins over the one of the field around it, as on a single control. */
function ownName(props: { "aria-label"?: string }) {
  return props["aria-label"] ? { "aria-labelledby": undefined } : undefined;
}

export type RadioGroupPrimitiveProps<Value> = Omit<
  RadioGroup.Props<Value | null>,
  "defaultValue" | "onValueChange" | "value"
> & {
  value: Value | null;
  onValueChange?(value: Value): void;
};

/** Choices of which one is taken. */
export function RadioGroupPrimitive<Value>({
  onValueChange,
  ...props
}: RadioGroupPrimitiveProps<Value>) {
  return (
    <RadioGroup<Value | null>
      {...ownName(props)}
      {...props}
      onValueChange={(next) => {
        if (next !== null) onValueChange?.(next);
      }}
    />
  );
}

/** Choices of which any number is taken. */
export function CheckboxGroupPrimitive(props: CheckboxGroup.Props) {
  return <CheckboxGroup {...ownName(props)} {...props} />;
}

type OptionProps<Props> = Omit<
  Props,
  "nativeButton" | "onKeyDown" | "ref" | "render"
> & {
  ref?: Ref<HTMLButtonElement>;
  autoFocus?: boolean;
};

export type RadioPrimitiveProps<Value> = OptionProps<Radio.Root.Props<Value>>;

// Base UI keeps Enter to itself, which would also hold back the key that submits a form.
function leaveSubmitKey(event: BaseUIEvent<KeyboardEvent>) {
  if (!isSubmitKey(event) || !event.currentTarget.closest("form")) return;
  event.preventBaseUIHandler();
  event.nativeEvent.preventDefault();
}

/** One choice of a `RadioGroupPrimitive`: a button in the caller's look. */
export function RadioPrimitive<Value>({
  ref,
  autoFocus,
  ...props
}: RadioPrimitiveProps<Value>) {
  return (
    <FieldOption>
      <Radio.Root
        {...props}
        onKeyDown={leaveSubmitKey}
        nativeButton
        render={<ButtonPrimitive ref={ref} autoFocus={autoFocus} />}
      />
    </FieldOption>
  );
}

/** One choice of a `CheckboxGroupPrimitive`: a button in the caller's look. */
export function CheckboxPrimitive({
  ref,
  autoFocus,
  ...props
}: OptionProps<Checkbox.Root.Props>) {
  return (
    <FieldOption>
      <Checkbox.Root
        {...props}
        nativeButton
        render={<ButtonPrimitive ref={ref} autoFocus={autoFocus} />}
      />
    </FieldOption>
  );
}
