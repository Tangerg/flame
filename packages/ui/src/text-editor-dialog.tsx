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
import { FormField } from "./form";
import { isImeKey } from "./keyboard";
import { Button } from "./button";
import { TextArea } from "./text-field";
import { Alert } from "./alert";
import { vocab } from "./vocabulary";
import { Modal, type ModalContainerProps } from "./modal";

const styles = stylex.create({
  editor: { maxHeight: "40dvh" },
  secondaryAction: { marginInlineEnd: "auto" },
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
  finalFocus?: ModalContainerProps["finalFocus"];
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
  const literal = font === "mono";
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
    <Modal open={open} onOpenChange={onOpenChange}>
      <Modal.Backdrop isDismissable={!busy} isKeyboardDismissDisabled={!!busy}>
        <Modal.Container initialFocus={editorRef} finalFocus={finalFocus}>
          <Modal.Dialog>
            <form onSubmit={submit} style={{ display: "contents" }}>
              <Modal.CloseTrigger aria-label={closeLabel} disabled={!!busy} />
              <Modal.Header>
                <Modal.Heading>{title}</Modal.Heading>
                {description && (
                  <Modal.Description>{description}</Modal.Description>
                )}
              </Modal.Header>
              <Modal.Body>
                <FormField label={label}>
                  <TextArea
                    ref={editorRef}
                    rows={4}
                    aria-label={label ?? title}
                    aria-describedby={error ? errorId : undefined}
                    // Code-face text is literal: spelling aids would rewrite paths and commands.
                    autoCapitalize={
                      autoCapitalize ?? (literal ? "none" : undefined)
                    }
                    autoCorrect={autoCorrect ?? (literal ? "off" : undefined)}
                    spellCheck={spellCheck ?? (literal ? false : undefined)}
                    value={value}
                    onKeyDown={submitShortcut}
                    onChange={(event) => onChange(event.target.value)}
                    aria-invalid={invalid || undefined}
                    readOnly={busy}
                    aria-disabled={busy || undefined}
                    {...stylex.props(
                      vocab.autosize,
                      literal && vocab.mono,
                      styles.editor,
                    )}
                  />
                </FormField>
                {error && (
                  <Alert ref={errorRef} id={errorId} status="danger">
                    <Alert.Indicator />
                    <Alert.Content>
                      <Alert.Description>{error}</Alert.Description>
                    </Alert.Content>
                  </Alert>
                )}
                {feedbackBody}
              </Modal.Body>
              <Modal.Footer>
                {secondaryAction && (
                  <Button
                    type="button"
                    variant="ghost"
                    disabled={busy}
                    onClick={secondaryAction.onClick}
                    {...stylex.props(styles.secondaryAction)}
                  >
                    {secondaryAction.label}
                  </Button>
                )}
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
                  disabled={saveDisabled}
                  variant="primary"
                  isPending={busy}
                >
                  {busy ? savingLabel : saveLabel}
                </Button>
              </Modal.Footer>
            </form>
          </Modal.Dialog>
        </Modal.Container>
      </Modal.Backdrop>
    </Modal>
  );
}
