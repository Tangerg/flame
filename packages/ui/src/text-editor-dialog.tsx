import * as stylex from "@stylexjs/stylex";
import type { Ref } from "react";
import { FormDialog, type FormDialogProps } from "./form-dialog";
import { FormField } from "./form";
import { TextArea } from "./text-field";
import { vocab } from "./vocabulary";

const styles = stylex.create({ editor: { maxHeight: "50dvh" } });

export interface TextEditorDialogProps extends Omit<
  FormDialogProps,
  "children" | "initialFocus" | "size" | "title"
> {
  title: string;
  /** Only when it says more than the title, which names the field otherwise. */
  label?: string;
  inputRef?: Ref<HTMLTextAreaElement>;
  readOnly?: boolean;
  value: string;
  onValueChange(value: string): void;
  /** Why the text was refused. */
  error?: string;
  /** Set text that is taken literally, such as paths and commands, in `mono`. */
  font?: "sans" | "mono";
}

/** One text that deserves more room than the place it is shown in. */
export function TextEditorDialog({
  label,
  inputRef,
  readOnly,
  value,
  onValueChange,
  error,
  font = "sans",
  ...dialog
}: TextEditorDialogProps) {
  const literal = font === "mono";
  const field = (
    <TextArea
      ref={inputRef}
      rows={4}
      aria-label={label ? undefined : dialog.title}
      // Spelling aids would rewrite paths and commands.
      autoCapitalize={literal ? "none" : undefined}
      autoCorrect={literal ? "off" : undefined}
      spellCheck={literal ? false : undefined}
      value={value}
      onChange={(event) => onValueChange(event.target.value)}
      disabled={dialog.isPending}
      readOnly={readOnly}
      {...stylex.props(literal && vocab.mono, styles.editor)}
    />
  );
  return (
    // Literal text has lines of its own, which should not break again.
    <FormDialog {...dialog} size={literal ? "xl" : "lg"}>
      <FormField label={label} error={error}>
        {field}
      </FormField>
    </FormDialog>
  );
}
