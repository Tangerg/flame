import {
  type ComponentProps,
  type FormEvent,
  type KeyboardEvent,
  type ReactNode,
  useId,
  useLayoutEffect,
  useRef,
} from "react";
import * as stylex from "@stylexjs/stylex";
import { Button } from "./button";
import { FormField } from "./form";
import { isImeKey } from "./keyboard";
import { ModalDialog } from "./modal-dialog";
import { TextArea } from "./text-field";
import { SystemMessage } from "./system-message";
const styles = stylex.create({
  editor: { maxHeight: "40dvh" },
});

interface TextEditorDialogProps extends Pick<
  ComponentProps<typeof TextArea>,
  "autoCapitalize" | "autoCorrect" | "spellCheck"
> {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  description?: ReactNode;
  closeLabel: string;
  /** A visible field label, only when it says more than the title; otherwise the title names the field. */
  label?: string;
  value: string;
  onChange: (value: string) => void;
  cancelLabel: string;
  saveLabel: string;
  savingLabel: string;
  busy?: boolean;
  error?: string;
  feedbackBody?: ReactNode;
  invalid?: boolean;
  saveDisabled?: boolean;
  onSave: () => void;
  font?: "sans" | "mono";
  secondaryAction?: { label: string; onClick: () => void };
  finalFocus?: ComponentProps<typeof ModalDialog>["finalFocus"];
}

export function TextEditorDialog({
  open,
  onOpenChange,
  title,
  description,
  closeLabel,
  label,
  value,
  onChange,
  cancelLabel,
  saveLabel,
  savingLabel,
  busy = false,
  error,
  feedbackBody,
  invalid = false,
  saveDisabled = false,
  onSave,
  font = "sans",
  secondaryAction,
  finalFocus,
  autoCapitalize,
  autoCorrect,
  spellCheck,
}: TextEditorDialogProps) {
  const editorRef = useRef<HTMLTextAreaElement>(null);
  const errorRef = useRef<HTMLDivElement>(null);
  const errorId = useId();
  useLayoutEffect(() => {
    if (error) errorRef.current?.scrollIntoView({ block: "nearest" });
  }, [error]);
  const submit = (event: FormEvent) => {
    event.preventDefault();
    if (!busy && !saveDisabled) onSave();
  };
  const submitShortcut = (event: KeyboardEvent<HTMLTextAreaElement>) => {
    if (
      event.key === "Enter" &&
      (event.metaKey || event.ctrlKey) &&
      !isImeKey(event.nativeEvent)
    ) {
      event.preventDefault();
      event.currentTarget.form?.requestSubmit();
    }
  };

  return (
    <ModalDialog
      open={open}
      onOpenChange={onOpenChange}
      dismissible={!busy}
      title={title}
      description={description}
      closeLabel={closeLabel}
      initialFocus={editorRef}
      finalFocus={finalFocus}
      onSubmit={submit}
      backdropSlot="text-editor-backdrop"
      auxiliaryAction={
        secondaryAction && (
          <Button
            type="button"
            variant="ghost"
            disabled={busy}
            onClick={secondaryAction.onClick}
          >
            {secondaryAction.label}
          </Button>
        )
      }
      footer={
        <>
          <Button
            type="button"
            variant="ghost"
            disabled={busy}
            onClick={() => onOpenChange(false)}
          >
            {cancelLabel}
          </Button>
          <Button
            type="submit"
            variant="primary"
            disabled={saveDisabled}
            pending={busy}
          >
            {busy ? savingLabel : saveLabel}
          </Button>
        </>
      }
    >
      <FormField label={label}>
        <TextArea
          ref={editorRef}
          rows={4}
          autosize
          styles={styles.editor}
          font={font}
          aria-label={label ?? title}
          aria-describedby={error ? errorId : undefined}
          invalid={invalid}
          autoCapitalize={autoCapitalize}
          autoCorrect={autoCorrect}
          spellCheck={spellCheck}
          value={value}
          pending={busy}
          onKeyDown={submitShortcut}
          onChange={(event) => onChange(event.target.value)}
        />
      </FormField>
      {error && (
        <SystemMessage ref={errorRef} id={errorId} variant="error">
          {error}
        </SystemMessage>
      )}
      {feedbackBody}
    </ModalDialog>
  );
}
