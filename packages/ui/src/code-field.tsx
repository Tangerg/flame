import * as stylex from "@stylexjs/stylex";
import type { ReactNode } from "react";
import { FormField } from "./form";
import { isImeKey } from "./keyboard";
import { TextArea, type TextAreaProps } from "./text-field";
import { leading, radius, space, type } from "./tokens.stylex";
import { vocab } from "./vocabulary";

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
});

export type CodeFieldProps = Pick<
  TextAreaProps,
  "ref" | "name" | "disabled" | "readOnly" | "autoFocus" | "placeholder"
> &
  (
    | { label: string; action?: ReactNode; "aria-label"?: never }
    | { "aria-label": string; label?: never; action?: never }
  ) & {
    hint?: ReactNode;
    error?: ReactNode;
    rows?: number | "fit";
    value: string;
    onValueChange(value: string): void;
    onSubmit?(): void;
    styles?: stylex.StyleXArray<stylex.StyleXStyles>;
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
  styles: extra,
  ...control
}: CodeFieldProps) {
  const fit = rows === "fit";
  const submit = !control.disabled && !control.readOnly && onSubmit;
  const editor = (
    <TextArea
      {...control}
      aria-keyshortcuts={submit ? "Control+Enter Meta+Enter" : undefined}
      fullWidth
      rows={fit ? value.split("\n", 12).length : rows}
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
      spellCheck={false}
      autoCorrect="off"
      autoCapitalize="none"
      {...stylex.props(
        vocab.mono,
        styles.code,
        fit && type.code,
        fit && styles.fit,
        extra,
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
