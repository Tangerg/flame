import * as stylex from "@stylexjs/stylex";
import type { ReactNode, Ref } from "react";
import { Field } from "../basic/field";
import { FormField } from "./form";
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
      ':is([data-slot="form-field"]:focus-within [data-text-limit])': "visible",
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

/** Shows the count while editing and announces when no more text fits. */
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
  ...control
}: LimitedTextFieldProps) {
  const length =
    control.rows === undefined
      ? value.length
      : value.replace(/\r\n/g, "\n").length;
  const full = length >= maxLength;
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
          <span
            aria-hidden
            data-text-limit=""
            dir="ltr"
            {...stylex.props(styles.count, type.uiXs, !full && styles.quiet)}
          >
            {length} / {maxLength}
          </span>
          <Field.Description
            render={<span />}
            role="status"
            className="sr-only"
          >
            {full && limitLabel}
          </Field.Description>
        </>
      }
    >
      {control.rows === undefined ? (
        <Input
          {...props}
          ref={control.ref}
          onChange={(event) => onValueChange(event.currentTarget.value)}
        />
      ) : (
        <TextArea
          {...props}
          rows={control.rows}
          ref={control.ref}
          onChange={(event) => onValueChange(event.currentTarget.value)}
        />
      )}
    </FormField>
  );
}
