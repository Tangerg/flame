import * as stylex from "@stylexjs/stylex";
import type { Ref } from "react";
import { CodeField } from "./code-field";
import { caretToEnd } from "./focus";
import { useSharedRef } from "./shared-ref";
import { FormDialog, type FormDialogProps } from "./form-dialog";
import { FormField } from "./form";
import { TextArea } from "./text-field";
import { color, space, type, weight } from "./tokens.stylex";
import { vocab } from "./vocabulary";

const styles = stylex.create({
  heading: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "baseline",
    justifyContent: "space-between",
    columnGap: space.s3,
    rowGap: space.s0_5,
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
    "--field-focus-shadow": "0 0 0 1px var(--focus)",
  },
});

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
  const ref = useSharedRef<HTMLTextAreaElement>(
    autoFocus ? caretToEnd : null,
    inputRef,
  );
  const control = { ref, autoFocus, disabled, readOnly, value };
  if (font === "mono") {
    return (
      <CodeField
        {...control}
        {...(label ? { label } : { "aria-label": title })}
        error={error}
        onValueChange={onValueChange}
        styles={[styles.editor, styles.literal]}
      />
    );
  }
  return (
    <FormField label={label} error={error}>
      <TextArea
        {...control}
        rows={4}
        aria-label={label ? undefined : title}
        onChange={(event) => onValueChange(event.target.value)}
        {...stylex.props(styles.editor)}
      />
    </FormField>
  );
}

export type TextEditorDialogProps = Omit<
  FormDialogProps,
  "children" | "initialFocus" | "size" | "title"
> &
  Omit<TextEditorFieldProps, "disabled" | "autoFocus"> & {
    /** A changing measure of the text, separate from the field's accessible name. */
    detail?: string;
  };

/** One text that deserves more room than the place it is shown in. */
export function TextEditorDialog({ detail, ...props }: TextEditorDialogProps) {
  const heading = detail ? (
    <span {...stylex.props(styles.heading)}>
      {props.title}
      <span {...stylex.props(type.uiSm, styles.detail, vocab.figures)}>
        {detail}
      </span>
    </span>
  ) : (
    props.title
  );
  return (
    <FormDialog
      {...props}
      title={heading}
      size={props.font === "mono" ? "xl" : "lg"}
    >
      <TextEditorField {...props} disabled={props.isPending} />
    </FormDialog>
  );
}
