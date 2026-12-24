import * as stylex from "@stylexjs/stylex";
import { FormDialog, type FormDialogProps } from "./form-dialog";
import { FormField } from "./form";
import { TextArea } from "./text-field";
import { vocab } from "./vocabulary";

const ROWS = 4;

const styles = stylex.create({
  // A field sized by its content ignores its rows.
  editor: { minHeight: `calc(${ROWS}lh + 0.75rem)`, maxHeight: "40dvh" },
});

export interface TextEditorDialogProps extends Omit<
  FormDialogProps,
  "children" | "initialFocus" | "title"
> {
  title: string;
  /** Only when it says more than the title, which names the field otherwise. */
  label?: string;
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
  value,
  onValueChange,
  error,
  font = "sans",
  ...dialog
}: TextEditorDialogProps) {
  const literal = font === "mono";
  const field = (
    <TextArea
      rows={ROWS}
      aria-label={label ? undefined : dialog.title}
      // Spelling aids would rewrite paths and commands.
      autoCapitalize={literal ? "none" : undefined}
      autoCorrect={literal ? "off" : undefined}
      spellCheck={literal ? false : undefined}
      value={value}
      onChange={(event) => onValueChange(event.target.value)}
      disabled={dialog.isPending}
      {...stylex.props(vocab.autosize, literal && vocab.mono, styles.editor)}
    />
  );
  return (
    <FormDialog {...dialog}>
      <FormField label={label} error={error}>
        {field}
      </FormField>
    </FormDialog>
  );
}
