import { useId, useLayoutEffect, useRef, type ReactNode } from "react";
import * as stylex from "@stylexjs/stylex";
import {
  Button,
  FormField,
  vocab,
  Alert,
  Icon,
  Input,
  Modal,
  type ModalContainerProps,
} from "@flame/ui";
import { type as typeStep } from "@flame/ui/tokens.stylex";
interface InputDialogProps {
  title: ReactNode;
  description?: ReactNode;
  label: string;
  value: string;
  busy: boolean;
  dismissible?: boolean;
  finalFocus?: ModalContainerProps["finalFocus"];
  error?: string | null;
  fieldError?: string;
  confirmLabel: string;
  cancelLabel: string;
  onChange?(value: string): void;
  onConfirm(): void;
  onClose(): void;
  browse?: { label: string; run(): void };
}

export function InputDialog(props: InputDialogProps) {
  const field = useRef<HTMLInputElement>(null);
  const errorRef = useRef<HTMLElement>(null);
  const errorId = useId();
  const setErrorElement = (element: HTMLElement | null) => {
    errorRef.current = element;
  };
  useLayoutEffect(() => {
    if (props.fieldError) field.current?.focus({ preventScroll: true });
    if (props.error || props.fieldError) errorRef.current?.scrollIntoView({ block: "nearest" });
  }, [props.error, props.fieldError]);
  return (
    <Modal
      open
      onOpenChange={(open) => {
        if (!open) props.onClose();
      }}
    >
      <Modal.Backdrop
        isDismissable={props.dismissible}
        isKeyboardDismissDisabled={!props.dismissible}
      >
        <Modal.Container initialFocus={field} finalFocus={props.finalFocus}>
          <Modal.Dialog>
            <form
              onSubmit={(event) => {
                event.preventDefault();
                if (!props.busy && props.value.trim()) props.onConfirm();
              }}
              style={{ display: "contents" }}
            >
              <Modal.Header>
                <Modal.Heading>{props.title}</Modal.Heading>
              </Modal.Header>
              <Modal.Body>
                <Modal.Description>{props.description}</Modal.Description>
                <FormField label={props.label}>
                  <Input
                    ref={field}
                    aria-label={props.label}
                    aria-describedby={props.fieldError || props.error ? errorId : undefined}
                    value={props.value}
                    onChange={(event) => props.onChange?.(event.target.value)}
                    autoComplete="off"
                    aria-invalid={Boolean(props.fieldError) || undefined}
                    readOnly={props.busy || !props.onChange}
                    aria-disabled={props.busy || undefined}
                    spellCheck={false}
                    autoCorrect="off"
                    autoCapitalize="none"
                    {...stylex.props(vocab.mono)}
                  />
                  {props.fieldError && (
                    <span
                      ref={setErrorElement}
                      id={errorId}
                      role="alert"
                      {...stylex.props(vocab.danger, typeStep.uiSm)}
                    >
                      {props.fieldError}
                    </span>
                  )}
                </FormField>
                {props.error && !props.fieldError && (
                  <Alert ref={setErrorElement} id={errorId} status="danger">
                    <Alert.Indicator />
                    <Alert.Content>
                      <Alert.Description>{props.error}</Alert.Description>
                    </Alert.Content>
                  </Alert>
                )}
              </Modal.Body>
              <Modal.Footer>
                <Button
                  type="button"
                  variant="secondary"
                  disabled={props.dismissible === false}
                  onClick={props.onClose}
                >
                  {props.cancelLabel}
                </Button>
                <Button
                  type="submit"
                  disabled={!props.value.trim()}
                  variant="primary"
                  isPending={props.busy}
                >
                  {props.confirmLabel}
                </Button>
              </Modal.Footer>
            </form>
          </Modal.Dialog>
        </Modal.Container>
      </Modal.Backdrop>
    </Modal>
  );
}
