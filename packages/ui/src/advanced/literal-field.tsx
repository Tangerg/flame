import type { ReactNode } from "react";
import { FormField } from "./form";
import { Input, type InputProps } from "../basic/text-field";

/** A labelled single line for paths, addresses and identifiers. */
export interface LiteralFieldProps extends Pick<
  InputProps,
  "id" | "ref" | "inputMode" | "placeholder" | "disabled" | "readOnly"
> {
  label: string;
  hint?: ReactNode;
  error?: ReactNode;
  action?: ReactNode;
  value: string;
  onValueChange(value: string): void;
}

/** Preserves the spelling of a technical value while the caller validates it. */
export function LiteralField({
  label,
  hint,
  error,
  action,
  ...control
}: LiteralFieldProps) {
  return (
    <FormField label={label} hint={hint} error={error} action={action}>
      <Input literal {...control} />
    </FormField>
  );
}
