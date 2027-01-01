import {
  useEffectEvent,
  useLayoutEffect,
  useRef,
  useState,
  type ReactNode,
} from "react";
import * as stylex from "@stylexjs/stylex";
import { Button } from "../basic/button";
import { useContentVisible } from "../content-visibility";
import {
  availableFocusTarget,
  caretToEnd,
  takeFreeFocus,
  useDialogButtonFocus,
} from "../focus";
import {
  FORM_FIELD_CONTROL,
  refusedControl,
  submitFromAnywhere,
} from "../basic/form-attempt";
import { Modal } from "../basic/modal";
import type { OverlayFocus } from "../basic/overlay";
import { space } from "../tokens.stylex";

const styles = stylex.create({
  form: { display: "contents" },
  body: { marginBlockStart: space.s4 },
  footer: { "--ghost-hang": 1 },
  secondary: { marginInlineEnd: "auto" },
  actions: {
    display: "flex",
    flexWrap: "wrap",
    justifyContent: "flex-end",
    gap: "inherit",
    minWidth: 0,
  },
});

export interface FormDialogProps {
  open: boolean;
  /** Waits while its place is hidden, and then goes on where it was. */
  resumeOnShow?: boolean;
  title: ReactNode;
  description?: ReactNode;
  invalidated?: string | false;
  size?: "sm" | "md" | "lg" | "xl";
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
  initialFocus?: OverlayFocus;
  finalFocus?: OverlayFocus;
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
  resumeOnShow = false,
  title,
  description,
  invalidated,
  size = "md",
  feedback,
  children,
  submitLabel,
  cancelLabel,
  secondaryAction,
  isPending = false,
  disabled: submitDisabled = false,
  initialFocus,
  finalFocus,
  onSubmit,
  onClose,
  onOpenChangeComplete,
}: FormDialogProps) {
  const isVisible = useContentVisible();
  const body = useRef<HTMLDivElement>(null);
  const editing = useRef<HTMLElement | null>(null);
  const [attempts, setAttempts] = useState(0);
  const answered = useRef(0);
  const disabled = submitDisabled || !!invalidated;
  const isRunning = isPending || secondaryAction?.isPending === true;
  const { cancel, confirm } = useDialogButtonFocus(disabled && !isRunning);
  const restoreFocus = useEffectEvent(() => {
    if (open && isVisible) takeFreeFocus(cancel.current);
  });
  useLayoutEffect(() => {
    if (attempts === answered.current || isRunning) return;
    const refused = refusedControl(body.current);
    if (refused) {
      refused.focus();
    } else {
      body.current?.scrollTo({ top: 0 });
      restoreFocus();
    }
    // An attempt that still keeps the form disabled has its answer ahead.
    if (refused || !disabled) answered.current = attempts;
  }, [attempts, isRunning, disabled, open, isVisible]);

  // An external store can settle the command before its reply replaces the fields.
  useLayoutEffect(() => {
    if (isRunning || !editing.current || editing.current.isConnected) return;
    editing.current = null;
    restoreFocus();
  });

  // Every way on with the form ends in the same place when a field refuses it.
  function attempt(command: () => void) {
    setAttempts((count) => count + 1);
    command();
  }

  function firstField() {
    const last = editing.current;
    if (
      resumeOnShow &&
      availableFocusTarget(last) &&
      body.current?.contains(last)
    ) {
      return last;
    }
    const field = body.current?.querySelector<HTMLElement>(FORM_FIELD_CONTROL);
    if (field instanceof HTMLInputElement) field.select();
    if (field instanceof HTMLTextAreaElement) {
      // Start a long document in the same place as its preview.
      if (field.scrollHeight > field.clientHeight) {
        field.setSelectionRange(0, 0);
        field.scrollTop = 0;
      } else {
        caretToEnd(field);
      }
    }
    return field ?? true;
  }

  return (
    <Modal
      open={open}
      resumeOnShow={resumeOnShow}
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
              <Modal.Header>
                <Modal.Heading>{title}</Modal.Heading>
                {(invalidated || description) && (
                  <Modal.Description aria-live="polite">
                    {invalidated || description}
                  </Modal.Description>
                )}
              </Modal.Header>
              <Modal.Body
                ref={body}
                onFocusCapture={(event) => {
                  if (event.currentTarget.contains(event.target)) {
                    editing.current = event.target;
                  }
                }}
                {...stylex.props(styles.body)}
              >
                {!invalidated && feedback}
                {children}
              </Modal.Body>
              <Modal.Footer {...stylex.props(styles.footer)}>
                {secondaryAction && (
                  <Button
                    variant="ghost"
                    disabled={
                      !!invalidated || isPending || secondaryAction.disabled
                    }
                    isPending={secondaryAction.isPending}
                    onClick={() => attempt(secondaryAction.onClick)}
                    {...stylex.props(styles.secondary)}
                  >
                    {secondaryAction.label}
                  </Button>
                )}
                <div {...stylex.props(styles.actions)}>
                  <Button
                    ref={cancel}
                    variant="tertiary"
                    disabled={isPending}
                    onClick={onClose}
                  >
                    {cancelLabel}
                  </Button>
                  <Button
                    ref={confirm}
                    type="submit"
                    variant="primary"
                    disabled={disabled || secondaryAction?.isPending}
                    isPending={isPending}
                  >
                    {submitLabel}
                  </Button>
                </div>
              </Modal.Footer>
            </form>
          </Modal.Dialog>
        </Modal.Container>
      </Modal.Backdrop>
    </Modal>
  );
}
