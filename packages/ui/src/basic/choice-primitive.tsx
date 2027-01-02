import { Checkbox } from "@base-ui/react/checkbox";
import { CheckboxGroup } from "@base-ui/react/checkbox-group";
import { Radio } from "@base-ui/react/radio";
import { RadioGroup } from "@base-ui/react/radio-group";
import type { BaseUIEvent } from "@base-ui/react/types";
import type { ComponentPropsWithRef, KeyboardEvent } from "react";
import { ButtonPrimitive } from "./button-primitive";
import { FieldOption } from "./field";
import { isSubmitKey } from "./form-attempt";

/** A name of its own wins over the one of the field around it, as on a single control. */
function ownName(props: { "aria-label"?: string }) {
  return props["aria-label"] ? { "aria-labelledby": undefined } : undefined;
}

interface GroupProps extends Omit<
  ComponentPropsWithRef<"div">,
  "defaultValue"
> {
  disabled?: boolean;
}

export interface RadioGroupPrimitiveProps<Value> extends GroupProps {
  value: Value | null;
  onValueChange?(value: Value): void;
}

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

export interface CheckboxGroupPrimitiveProps extends GroupProps {
  value: string[];
  onValueChange?(value: string[]): void;
}

/** Choices of which any number is taken. */
export function CheckboxGroupPrimitive({
  onValueChange,
  ...props
}: CheckboxGroupPrimitiveProps) {
  return (
    <CheckboxGroup
      {...ownName(props)}
      {...props}
      onValueChange={(next) => onValueChange?.(next)}
    />
  );
}

interface ChoiceProps<Value> extends Omit<
  ComponentPropsWithRef<"button">,
  "onKeyDown" | "value"
> {
  value: Value;
}

// Base UI keeps Enter to itself, which would also hold back the key that submits a form.
function leaveSubmitKey(event: BaseUIEvent<KeyboardEvent>) {
  if (!isSubmitKey(event) || !event.currentTarget.closest("form")) return;
  event.preventBaseUIHandler();
  event.nativeEvent.preventDefault();
}

/** One choice of a `RadioGroupPrimitive`: a button in the caller's look. */
export function RadioPrimitive<Value>({
  value,
  disabled,
  ...button
}: ChoiceProps<Value>) {
  return (
    <FieldOption>
      <Radio.Root
        value={value}
        disabled={disabled}
        onKeyDown={leaveSubmitKey}
        nativeButton
        render={<ButtonPrimitive {...button} />}
      />
    </FieldOption>
  );
}

/** One choice of a `CheckboxGroupPrimitive`: a button in the caller's look. */
export function CheckboxPrimitive({
  value,
  disabled,
  ...button
}: ChoiceProps<string>) {
  return (
    <FieldOption>
      <Checkbox.Root
        value={value}
        disabled={disabled}
        nativeButton
        render={<ButtonPrimitive {...button} />}
      />
    </FieldOption>
  );
}
