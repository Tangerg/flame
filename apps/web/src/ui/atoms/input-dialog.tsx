import { useId, useLayoutEffect, useRef, type ReactNode } from "react";
import * as stylex from "@stylexjs/stylex";
import { FolderOpen } from "@flame/icons/react";
import {
  Button,
  FormField,
  FormGroup,
  vocab,
  Alert,
  Icon,
  Input,
  Modal,
  type ModalContainerProps,
} from "@flame/ui";
import { layout, type as typeStep } from "@flame/ui/tokens.stylex";

const styles = stylex.create({
  pathRow: { display: "flex", flexWrap: "wrap", alignItems: "center", gap: layout.controlGap },
  path: { flex: "1 1 15ch", minWidth: 0 },
});

interface InputDialogProps {
  open: boolean;
  title: ReactNode;
  description?: ReactNode;
  label: string;
  kind?: "text" | "path";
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
  onOpenChangeComplete?(open: boolean): void;
  browse?: { label: string; run(): void };
}

export function InputDialog(props: InputDialogProps) {
  const field = useRef<HTMLInputElement>(null);
  const browse = useRef<HTMLButtonElement>(null);
  const errorRef = useRef<HTMLElement>(null);
  const errorId = useId();
  const Field = props.browse ? FormGroup : FormField;
  const setErrorElement = (element: HTMLElement | null) => {
    errorRef.current = element;
  };
  useLayoutEffect(() => {
    if (props.fieldError) field.current?.focus({ preventScroll: true });
    if (props.error || props.fieldError) errorRef.current?.scrollIntoView({ block: "nearest" });
  }, [props.error, props.fieldError]);
  return (
    <Modal
      open={props.open}
      onOpenChange={(open) => {
        if (!open) props.onClose();
      }}
      onOpenChangeComplete={props.onOpenChangeComplete}
    >
      <Modal.Backdrop
        isDismissable={props.dismissible}
        isKeyboardDismissDisabled={!props.dismissible}
      >
        <Modal.Container
          initialFocus={props.browse && !props.value ? browse : field}
          finalFocus={props.finalFocus}
        >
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
                {props.description && <Modal.Description>{props.description}</Modal.Description>}
                <Field label={props.label}>
                  <span {...stylex.props(props.browse && styles.pathRow)}>
                    <Input
                      ref={field}
                      fullWidth={!props.browse}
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
                      {...stylex.props(
                        props.kind === "path" && vocab.mono,
                        props.browse && styles.path,
                      )}
                    />
                    {props.browse && (
                      <Button
                        ref={browse}
                        type="button"
                        variant="tertiary"
                        disabled={props.busy}
                        onClick={props.browse.run}
                      >
                        <Icon glyph={FolderOpen} size="sm" />
                        {props.browse.label}
                      </Button>
                    )}
                  </span>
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
                </Field>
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
                  variant="tertiary"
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
