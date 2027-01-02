import * as stylex from "@stylexjs/stylex";
import type { ReactNode, Ref } from "react";
import { Field } from "../basic/field";
import { FormField } from "./form";
import { formMark } from "../basic/form-attempt.stylex";
import { Input, TextArea } from "../basic/text-field";
import { color, type } from "../tokens.stylex";

const styles = stylex.create({
  count: {
    flexShrink: 0,
    whiteSpace: "nowrap",
    fontVariantNumeric: "tabular-nums",
  },
  quiet: {
    color: color.muted,
    visibility: {
      default: "hidden",
      [`:is(${formMark.field}:focus-within *)`]: "visible",
    },
  },
});

/** A controlled input or textarea with the browser's native length limit. */
export type LimitedTextFieldProps = {
  label: string;
  hint?: ReactNode;
  error?: ReactNode;
  maxLength: number;
  limitLabel: string;
  value: string;
  onValueChange(value: string): void;
  placeholder?: string;
  disabled?: boolean;
  readOnly?: boolean;
} & (
  | { rows?: undefined; ref?: Ref<HTMLInputElement> }
  | { rows: number; ref?: Ref<HTMLTextAreaElement> }
);

const CROWDED = 0.8;

/** Shows the count while room runs out and announces when no more text fits. */
export function LimitedTextField({
  label,
  hint,
  error,
  maxLength,
  limitLabel,
  value,
  onValueChange,
  placeholder,
  disabled,
  readOnly,
  rows,
  ref,
}: LimitedTextFieldProps) {
  const length =
    rows === undefined ? value.length : value.replace(/\r\n/g, "\n").length;
  const full = length >= maxLength;
  const crowded = length >= maxLength * CROWDED;
  const props = {
    value,
    maxLength,
    placeholder,
    disabled,
    readOnly,
    fullWidth: true,
  };
  return (
    <FormField
      label={label}
      hint={hint}
      error={error}
      detail={
        <>
          {crowded && (
            <span
              aria-hidden
              dir="ltr"
              {...stylex.props(styles.count, type.uiXs, !full && styles.quiet)}
            >
              {length} / {maxLength}
            </span>
          )}
          <Field.Description>
            <span role="status" className="sr-only">
              {full && limitLabel}
            </span>
          </Field.Description>
        </>
      }
    >
      {rows === undefined ? (
        <Input
          {...props}
          ref={ref}
          onChange={(event) => onValueChange(event.currentTarget.value)}
        />
      ) : (
        <TextArea
          {...props}
          rows={rows}
          ref={ref}
          onChange={(event) => onValueChange(event.currentTarget.value)}
        />
      )}
    </FormField>
  );
}
