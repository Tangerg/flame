import {
  useLayoutEffect,
  useRef,
  useState,
  type KeyboardEvent,
  type ReactNode,
} from "react";
import * as stylex from "@stylexjs/stylex";
import { Button } from "./button";
import { caretToEnd } from "./focus";
import { isImeKey } from "./keyboard";
import { Modal, type ModalContainerProps } from "./modal";
import { color, space, type } from "./tokens.stylex";

const styles = stylex.create({
  form: { display: "contents" },
  header: { gap: space.s1 },
  description: { margin: 0, color: color.muted, textWrap: "pretty" },
  body: { marginBlockStart: space.s4, color: color.foreground },
  secondary: { "--ghost-hang": 1, marginInlineEnd: "auto" },
});

const CONTROL =
  ':is(input,textarea,button,[tabindex]):not(:disabled,[tabindex="-1"])';
const FIRST_FIELD = `[data-slot="form-field"] ${CONTROL}`;
const REFUSED_FIELD = '[data-slot="form-field"][data-invalid]';

/** In a refused group, the control that the refusal is about. */
function refusedControl(body: HTMLElement | null) {
  const field = body?.querySelector(REFUSED_FIELD);
  return (
    field?.querySelector<HTMLElement>('[aria-invalid="true"]') ??
    field?.querySelector<HTMLElement>(CONTROL)
  );
}

export interface FormDialogProps {
  open: boolean;
  title: ReactNode;
  description?: ReactNode;
  size?: "sm" | "md" | "lg";
  /** What became of the last attempt, unless a field says so itself. */
  feedback?: ReactNode;
  /** The fields. */
  children: ReactNode;
  submitLabel: string;
  cancelLabel: string;
  /**
   * Another way on with what was entered. It can run while the fields stay open,
   * and `feedback` then takes its answer.
   */
  secondaryAction?: {
    label: string;
    onClick(): void;
    isPending?: boolean;
    disabled?: boolean;
  };
  /** The submitted command is running; the dialog stays for its answer. */
  isPending?: boolean;
  /** Keeps it from being submitted, not from being left. */
  disabled?: boolean;
  /** Focus starts in the first field otherwise. */
  initialFocus?: ModalContainerProps["initialFocus"];
  finalFocus?: ModalContainerProps["finalFocus"];
  onSubmit(): void;
  onClose(): void;
  onOpenChangeComplete?(open: boolean): void;
}

/**
 * Fields and the one command that uses them. A press outside never drops what was
 * entered, and a refused field takes the focus.
 */
export function FormDialog({
  open,
  title,
  description,
  size = "md",
  feedback,
  children,
  submitLabel,
  cancelLabel,
  secondaryAction,
  isPending = false,
  disabled = false,
  initialFocus,
  finalFocus,
  onSubmit,
  onClose,
  onOpenChangeComplete,
}: FormDialogProps) {
  const body = useRef<HTMLDivElement>(null);
  const [attempts, setAttempts] = useState(0);
  const answered = useRef(0);
  const isRunning = isPending || secondaryAction?.isPending === true;
  useLayoutEffect(() => {
    if (attempts === answered.current || isRunning) return;
    const refused = refusedControl(body.current);
    if (refused) refused.focus();
    else body.current?.scrollTo({ top: 0 });
    // An attempt that still keeps the form disabled has its answer ahead.
    if (refused || !disabled) answered.current = attempts;
  }, [attempts, isRunning, disabled]);

  // Every way on with the form ends in the same place when a field refuses it.
  function attempt(command: () => void) {
    setAttempts((count) => count + 1);
    command();
  }

  const firstField = () => {
    const field = body.current?.querySelector<HTMLElement>(FIRST_FIELD);
    if (field instanceof HTMLInputElement) field.select();
    if (field instanceof HTMLTextAreaElement) caretToEnd(field);
    return field ?? true;
  };

  function submitFromAnywhere(event: KeyboardEvent<HTMLFormElement>) {
    if (
      event.key !== "Enter" ||
      !(event.metaKey || event.ctrlKey) ||
      isImeKey(event.nativeEvent) ||
      // React also delivers the keys pressed in a popup of the form.
      !event.currentTarget.contains(event.target as Node)
    )
      return;
    event.preventDefault();
    event.currentTarget.requestSubmit();
  }

  return (
    <Modal
      open={open}
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      onOpenChangeComplete={onOpenChangeComplete}
    >
      <Modal.Backdrop
        isDismissable={false}
        isKeyboardDismissDisabled={isPending}
      >
        <Modal.Container
          size={size}
          initialFocus={initialFocus ?? firstField}
          finalFocus={finalFocus}
        >
          <Modal.Dialog>
            <form
              noValidate
              onKeyDown={submitFromAnywhere}
              onSubmit={(event) => {
                event.preventDefault();
                // Its owner may render the dialog inside another form.
                event.stopPropagation();
                if (!isRunning && !disabled) attempt(onSubmit);
              }}
              {...stylex.props(styles.form)}
            >
              <Modal.Header {...stylex.props(styles.header)}>
                <Modal.Heading>{title}</Modal.Heading>
                {description && (
                  <Modal.Description
                    {...stylex.props(styles.description, type.uiMd)}
                  >
                    {description}
                  </Modal.Description>
                )}
              </Modal.Header>
              <Modal.Body ref={body} {...stylex.props(styles.body)}>
                {feedback}
                {children}
              </Modal.Body>
              <Modal.Footer>
                {secondaryAction && (
                  <Button
                    variant="ghost"
                    disabled={isPending || secondaryAction.disabled}
                    isPending={secondaryAction.isPending}
                    onClick={() => attempt(secondaryAction.onClick)}
                    {...stylex.props(styles.secondary)}
                  >
                    {secondaryAction.label}
                  </Button>
                )}
                <Button
                  variant="tertiary"
                  disabled={isPending}
                  onClick={onClose}
                >
                  {cancelLabel}
                </Button>
                <Button
                  type="submit"
                  variant="primary"
                  disabled={disabled || secondaryAction?.isPending}
                  isPending={isPending}
                >
                  {submitLabel}
                </Button>
              </Modal.Footer>
            </form>
          </Modal.Dialog>
        </Modal.Container>
      </Modal.Backdrop>
    </Modal>
  );
}
