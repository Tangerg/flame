import { useState, type ChangeEvent, type KeyboardEvent } from "react";
import { FormField } from "./form";
import { isImeKey } from "../keyboard";
import { Input, TextArea } from "../basic/text-field";

export interface CommitFieldProps {
  label: string;
  value: string;
  type?: "text" | "number" | "multiline";
  step?: number;
  readOnly?: boolean;
  validate?(text: string): string | undefined;
  onCommit(text: string): void;
}

export function CommitField({
  label,
  value,
  type = "text",
  step,
  readOnly,
  validate,
  onCommit,
}: CommitFieldProps) {
  const [draft, setDraft] = useState<{ from: string; text: string }>();
  if (draft && draft.from !== value) setDraft(undefined);
  const text = draft?.text ?? value;
  const changed = text !== value;
  const error = changed ? validate?.(text) : undefined;
  function commit() {
    if (!draft || readOnly || error) return;
    setDraft(undefined);
    if (changed) onCommit(text);
  }
  const control = {
    value: text,
    readOnly,
    onChange(event: ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) {
      setDraft({ from: value, text: event.currentTarget.value });
    },
    onBlur: commit,
    onKeyDown(event: KeyboardEvent<HTMLInputElement | HTMLTextAreaElement>) {
      if (event.defaultPrevented || isImeKey(event.nativeEvent)) return;
      if (event.key === "Escape" && changed) {
        event.preventDefault();
        event.stopPropagation();
        setDraft(undefined);
      } else if (event.key === "Enter" && type !== "multiline") {
        event.preventDefault();
        commit();
      }
    },
  };
  return (
    <FormField label={label} error={error}>
      {type === "multiline" ? (
        <TextArea {...control} rows={1} />
      ) : (
        <Input
          {...control}
          type={type}
          step={step}
          inputMode={type === "number" ? "decimal" : undefined}
        />
      )}
    </FormField>
  );
}
