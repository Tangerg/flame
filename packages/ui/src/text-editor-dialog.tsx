import * as stylex from "@stylexjs/stylex";
import type { Ref } from "react";
import { FormDialog, type FormDialogProps } from "./form-dialog";
import { FormField } from "./form";
import { TextArea } from "./text-field";
import { color, leading, space, type, weight } from "./tokens.stylex";
import { vocab } from "./vocabulary";

const styles = stylex.create({
  heading: {
    display: "flex",
    alignItems: "baseline",
    justifyContent: "space-between",
    gap: space.s3,
  },
  detail: {
    color: color.muted,
    fontWeight: weight.regular,
    whiteSpace: "nowrap",
  },
  editor: { maxHeight: "50dvh" },
  literal: {
    height: "min(20lh, 50dvh)",
    resize: "none",
    paddingBlock: space.s3,
    paddingInline: space.s4,
    lineHeight: leading.relaxed,
    tabSize: 4,
    "--field-focus-shadow": "0 0 0 1px var(--focus)",
  },
});

export interface TextEditorDialogProps extends Omit<
  FormDialogProps,
  "children" | "initialFocus" | "size" | "title"
> {
  title: string;
  /** A changing measure of the text, separate from the field's accessible name. */
  detail?: string;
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
  detail,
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
      {...stylex.props(
        styles.editor,
        literal && vocab.mono,
        literal && styles.literal,
      )}
    />
  );
  return (
    // Literal text has lines of its own, which should not break again.
    <FormDialog
      {...dialog}
      title={
        detail ? (
          <span {...stylex.props(styles.heading)}>
            {dialog.title}
            <span {...stylex.props(type.uiSm, styles.detail, vocab.figures)}>
              {detail}
            </span>
          </span>
        ) : (
          dialog.title
        )
      }
      size={literal ? "xl" : "lg"}
    >
      <FormField label={label} error={error}>
        {field}
      </FormField>
    </FormDialog>
  );
}
