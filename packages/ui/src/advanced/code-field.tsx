import * as stylex from "@stylexjs/stylex";
import type { ReactNode } from "react";
import { FormField } from "./form";
import { isImeKey } from "../keyboard";
import { TextArea, type TextAreaProps } from "../basic/text-field";
import { leading, radius, space, type } from "../tokens.stylex";

const styles = stylex.create({
  code: {
    tabSize: 4,
    lineHeight: leading.relaxed,
  },
  fit: {
    display: "block",
    minHeight: "1lh",
    maxHeight: "12lh",
    paddingBlock: space.s2_5,
    borderRadius: radius.sm,
  },
  page: {
    height: "min(20lh, 50dvh)",
    resize: "none",
    paddingBlock: space.s3,
    paddingInline: space.s4,
  },
});

export type CodeFieldProps = Pick<
  TextAreaProps,
  | "ref"
  | "name"
  | "disabled"
  | "readOnly"
  | "autoFocus"
  | "placeholder"
  | "hang"
> &
  (
    | { label: string; action?: ReactNode; "aria-label"?: never }
    | { "aria-label": string; label?: never; action?: never }
  ) & {
    hint?: ReactNode;
    error?: ReactNode;
    /** `fit` is as high as its text, and `page` always shows a page of it. */
    rows?: number | "fit" | "page";
    value: string;
    onValueChange(value: string): void;
    onSubmit?(): void;
  };

export function CodeField({
  label,
  hint,
  error,
  action,
  rows = 4,
  value,
  onValueChange,
  onSubmit,
  ...control
}: CodeFieldProps) {
  const fit = rows === "fit";
  const page = rows === "page";
  const submit = !control.disabled && !control.readOnly && onSubmit;
  const editor = (
    <TextArea
      {...control}
      aria-keyshortcuts={submit ? "Control+Enter Meta+Enter" : undefined}
      fullWidth
      literal
      rows={fit ? value.split("\n", 12).length : page ? undefined : rows}
      value={value}
      onChange={(event) => onValueChange(event.currentTarget.value)}
      onKeyDown={(event) => {
        if (
          !submit ||
          event.defaultPrevented ||
          event.key !== "Enter" ||
          !(event.metaKey || event.ctrlKey) ||
          isImeKey(event.nativeEvent)
        ) {
          return;
        }
        event.preventDefault();
        if (!event.repeat) submit();
      }}
      {...stylex.props(
        styles.code,
        fit && [type.code, styles.fit],
        page && styles.page,
      )}
    />
  );
  return label === undefined ? (
    <FormField hint={hint} error={error}>
      {editor}
    </FormField>
  ) : (
    <FormField label={label} action={action} hint={hint} error={error}>
      {editor}
    </FormField>
  );
}
