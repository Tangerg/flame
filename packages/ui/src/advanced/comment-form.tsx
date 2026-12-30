import { useRef, type ReactNode, type Ref } from "react";
import { Button } from "../basic/button";
import { bequeathFocus } from "../basic/record-focus";
import { Form, FormActions, FormField } from "./form";
import { useSharedRef } from "../shared-ref";
import { TextArea } from "../basic/text-field";

export interface CommentFormProps {
  labels: { field: string; actions: string; submit: string };
  value: string;
  onValueChange(value: string): void;
  onSubmit(text: string): void;
  inputRef?: Ref<HTMLTextAreaElement>;
  rows?: number;
  submitDisabled?: boolean;
  limit?: { max: number; message: string };
  error?: string;
  action?: ReactNode;
  auxiliaryAction?: ReactNode;
  children?: ReactNode;
}

export function CommentForm({
  labels,
  value,
  onValueChange,
  onSubmit,
  inputRef,
  rows,
  submitDisabled,
  limit,
  error,
  action,
  auxiliaryAction,
  children,
}: CommentFormProps) {
  const input = useRef<HTMLTextAreaElement>(null);
  const text = value.trim();
  const problem =
    error ?? (limit && text.length > limit.max ? limit.message : undefined);
  const blocked = submitDisabled || !text;
  return (
    <Form
      ref={bequeathFocus}
      onSubmit={(event) => {
        event.preventDefault();
        if (blocked || problem) return;
        input.current?.focus({ preventScroll: true });
        onSubmit(text);
      }}
    >
      {children}
      <FormField label={labels.field} action={action} error={problem}>
        <TextArea
          ref={useSharedRef(input, inputRef)}
          rows={rows}
          required
          value={value}
          onChange={(event) => onValueChange(event.target.value)}
        />
      </FormField>
      <FormActions label={labels.actions} auxiliaryAction={auxiliaryAction}>
        <Button type="submit" variant="primary" disabled={blocked}>
          {labels.submit}
        </Button>
      </FormActions>
    </Form>
  );
}
