import * as stylex from "@stylexjs/stylex";
import type { Ref } from "react";
import { caretToEnd } from "./focus";
import { useSharedRef } from "./shared-ref";
import { FormDialog, type FormDialogProps } from "./form-dialog";
import { FormField } from "./form";
import { TextArea } from "./text-field";
import { vocab } from "./vocabulary";

const styles = stylex.create({ editor: { maxHeight: "50dvh" } });

export interface TextEditorFieldProps {
  title: string;
  /** Only when it says more than the title, which names the field otherwise. */
  label?: string;
  inputRef?: Ref<HTMLTextAreaElement>;
  autoFocus?: boolean;
  disabled?: boolean;
  readOnly?: boolean;
  value: string;
  onValueChange(value: string): void;
  /** Why the text was refused. */
  error?: string;
  /** Set text that is taken literally, such as paths and commands, in `mono`. */
  font?: "sans" | "mono";
}

export function TextEditorField({
  title,
  label,
  inputRef,
  autoFocus,
  disabled,
  readOnly,
  value,
  onValueChange,
  error,
  font = "sans",
}: TextEditorFieldProps) {
  const literal = font === "mono";
  const field = (
    <TextArea
      ref={useSharedRef<HTMLTextAreaElement>(
        autoFocus ? caretToEnd : null,
        inputRef,
      )}
      rows={4}
      aria-label={label ? undefined : title}
      autoFocus={autoFocus}
      // Spelling aids would rewrite paths and commands.
      autoCapitalize={literal ? "none" : undefined}
      autoCorrect={literal ? "off" : undefined}
      spellCheck={literal ? false : undefined}
      value={value}
      onChange={(event) => onValueChange(event.target.value)}
      disabled={disabled}
      readOnly={readOnly}
      {...stylex.props(literal && vocab.mono, styles.editor)}
    />
  );
  return (
    <FormField label={label} error={error}>
      {field}
    </FormField>
  );
}

export type TextEditorDialogProps = Omit<
  FormDialogProps,
  "children" | "initialFocus" | "size" | "title"
> &
  Omit<TextEditorFieldProps, "disabled" | "autoFocus">;

/** One text that deserves more room than the place it is shown in. */
export function TextEditorDialog(props: TextEditorDialogProps) {
  return (
    <FormDialog {...props} size={props.font === "mono" ? "xl" : "lg"}>
      <TextEditorField {...props} disabled={props.isPending} />
    </FormDialog>
  );
}
