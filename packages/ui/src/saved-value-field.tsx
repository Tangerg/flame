import * as stylex from "@stylexjs/stylex";
import type { ChangeEvent, ReactNode } from "react";
import { Button } from "./button";
import { FormField } from "./form";
import { SecretField, type SecretFieldProps } from "./secret-field";
import { TextArea } from "./text-field";
import { vocab } from "./vocabulary";

const styles = stylex.create({
  literal: { maxHeight: "6lh" },
});

export type SavedValueChange = { op: "set"; value: string } | { op: "clear" };

export type SavedValueFieldProps = {
  label: string;
  name?: string;
  hint?: ReactNode;
  error?: ReactNode;
  disabled?: boolean;
  placeholder?: string;
  labels: {
    clear: string;
    keep: string;
    cleared: string;
    clearLabel?: string;
    keepLabel?: string;
  };
  change?: SavedValueChange;
  onChange(change: SavedValueChange | undefined): void;
} & (
  | {
      secret: Pick<SecretFieldProps, "showLabel" | "hideLabel">;
      saved: boolean;
    }
  | { secret?: never; saved?: string }
);

export function SavedValueField({
  label,
  name,
  hint,
  error,
  disabled,
  placeholder,
  labels,
  secret,
  saved,
  change,
  onChange,
}: SavedValueFieldProps) {
  const stored = secret ? saved : saved !== undefined;
  const original = secret ? "" : (saved ?? "");
  const clearing = change?.op === "clear";
  const field = {
    name,
    disabled,
    value: change?.op === "set" ? change.value : clearing ? "" : original,
    placeholder: clearing ? labels.cleared : placeholder,
    onChange: (event: ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) => {
      const value = event.currentTarget.value;
      onChange(value === original ? undefined : { op: "set", value });
    },
  };
  return (
    <FormField
      label={label}
      hint={hint}
      error={error}
      action={
        stored && (
          <Button
            type="button"
            variant="ghost"
            disabled={disabled}
            aria-label={clearing ? labels.keepLabel : labels.clearLabel}
            onClick={() => onChange(clearing ? undefined : { op: "clear" })}
          >
            {clearing ? labels.keep : labels.clear}
          </Button>
        )
      }
    >
      {secret ? (
        <SecretField
          {...field}
          showLabel={secret.showLabel}
          hideLabel={secret.hideLabel}
        />
      ) : (
        <TextArea
          {...field}
          autoComplete="off"
          autoCapitalize="none"
          autoCorrect="off"
          spellCheck={false}
          rows={1}
          {...stylex.props(vocab.mono, styles.literal)}
        />
      )}
    </FormField>
  );
}
