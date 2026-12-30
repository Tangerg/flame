import type { ChangeEvent, ReactNode, Ref } from "react";
import { FormField } from "./form";
import { useSharedRef } from "../shared-ref";
import { Input } from "../basic/text-field";
import { useInputValidity } from "./use-input-validity";

export interface DateTimeFieldOptions {
  type: "date" | "time" | "datetime-local";
  value: string;
  onValueChange(value: string): void;
  min?: string;
  max?: string;
  disabled?: boolean;
  incomplete: string;
  inverted: string;
  earliest(min: string): string;
  latest(max: string): string;
  overnight(min: string, max: string): string;
}

export function useDateTimeField({
  type,
  value,
  onValueChange,
  min,
  max,
  disabled,
  incomplete,
  inverted,
  earliest,
  latest,
  overnight,
}: DateTimeFieldOptions) {
  const { input, issue, discard } = useInputValidity((control) => {
    const { rangeUnderflow, rangeOverflow } = control.validity;
    if (rangeUnderflow && rangeOverflow) {
      return type === "time" ? overnight(control.min, control.max) : inverted;
    }
    if (rangeUnderflow) return earliest(control.min.replace("T", " "));
    if (rangeOverflow) return latest(control.max.replace("T", " "));
    return incomplete;
  });
  return {
    invalid: issue !== undefined,
    issue,
    discard,
    input: {
      ...input,
      type,
      min,
      max,
      disabled,
      value,
      step: type === "date" ? undefined : "any",
      onChange(event: ChangeEvent<HTMLInputElement>) {
        onValueChange(event.currentTarget.value);
      },
    },
  };
}

export interface DateTimeFieldProps {
  ref?: Ref<HTMLInputElement>;
  "aria-label"?: string;
  label: string;
  field: ReturnType<typeof useDateTimeField>;
  error?: ReactNode;
  errorRef?: Ref<HTMLDivElement>;
}

export function DateTimeField({
  ref,
  "aria-label": name,
  label,
  field,
  error,
  errorRef,
}: DateTimeFieldProps) {
  const shared = useSharedRef<HTMLInputElement>(field.input.ref, ref);
  return (
    <FormField label={label} error={field.issue ?? error} errorRef={errorRef}>
      <Input
        {...field.input}
        ref={shared}
        {...(name && { "aria-label": name, "aria-labelledby": undefined })}
      />
    </FormField>
  );
}
