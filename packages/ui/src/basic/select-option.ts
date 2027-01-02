import type { ComponentPropsWithRef, ReactNode } from "react";
import type { Searchable } from "./search-words";

export interface SelectOption<
  Value extends string | number,
> extends Searchable {
  value: Value;
  /** Stands in the trigger once chosen, and is what typing jumps to. */
  label: string;
  /** Says what the choice means, on the lines below its label. */
  description?: ReactNode;
  /** A short fact at the end of the line, such as a count. */
  detail?: ReactNode;
  /** Shows what the choice looks like, before its label and in the trigger. */
  preview?: ReactNode;
  /** The font family a typeface shows its own name in. */
  fontFamily?: string;
  disabled?: boolean;
}

export interface SelectChoiceProps<Value extends string | number> extends Omit<
  ComponentPropsWithRef<"button">,
  "children" | "onChange" | "type" | "value"
> {
  options: readonly SelectOption<Value>[];
  /** `null` shows the placeholder. */
  value: Value | null;
  onValueChange(value: NoInfer<Value>): void;
  placeholder?: string;
}
