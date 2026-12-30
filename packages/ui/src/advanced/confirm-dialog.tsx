import { useState, type ReactNode, type RefObject } from "react";
import * as stylex from "@stylexjs/stylex";
import { Button, type ButtonProps } from "../basic/button";
import { DialogPresence } from "../dialog-presence";
import { useDialogButtonFocus, useFocusReturn } from "../focus";
import { AlertDialog, type ModalContainerProps } from "../basic/modal";
import { color } from "../tokens.stylex";

const styles = stylex.create({
  body: { color: color.foreground },
  description: { margin: 0, color: color.muted, textWrap: "pretty" },
});

export interface Confirmation {
  label: string;
  title: string;
  description: string;
  cancelLabel: string;
  invalidated: string;
  onConfirm(): void;
}

export interface ConfirmButtonProps
  extends
    Confirmation,
    Pick<
      ButtonProps,
      "disabled" | "focusableWhenDisabled" | "isPending" | "size" | "variant"
    > {
  target: string | number;
}

export function useActionConfirmation(
  action: Confirmation,
  target: string | number | object | undefined,
  disabled: boolean,
  returnTo?: RefObject<HTMLElement | null>,
) {
  const { openedFrom, finalFocus } = useFocusReturn();
  const [request, setRequest] = useState<
    Pick<Confirmation, "label" | "title" | "description"> & {
      target: string | number | object;
    }
  >();
  const blocked = disabled || request?.target !== target;
  return {
    open(trigger: HTMLButtonElement) {
      if (disabled || target === undefined) return;
      openedFrom(trigger, returnTo?.current ?? trigger);
      const { label, title, description } = action;
      setRequest({ target, label, title, description });
    },
    dialog: (
      <DialogPresence>
        {request && (
          <ConfirmDialog
            open
            destructive
            title={request.title}
            description={request.description}
            confirmLabel={request.label}
            cancelLabel={action.cancelLabel}
            invalidated={blocked && action.invalidated}
            finalFocus={finalFocus}
            onCancel={() => setRequest(undefined)}
            onConfirm={() => {
              if (blocked) return;
              if (returnTo?.current) openedFrom(returnTo.current);
              setRequest(undefined);
              action.onConfirm();
            }}
          />
        )}
      </DialogPresence>
    ),
  };
}

export function ConfirmButton({
  target,
  variant = "ghost",
  disabled,
  isPending,
  focusableWhenDisabled,
  size,
  ...action
}: ConfirmButtonProps) {
  const confirmation = useActionConfirmation(
    action,
    target,
    !!(disabled || isPending),
  );
  return (
    <>
      <Button
        variant={variant}
        disabled={disabled}
        isPending={isPending}
        focusableWhenDisabled={focusableWhenDisabled}
        size={size}
        aria-haspopup="dialog"
        onClick={(event) => confirmation.open(event.currentTarget)}
      >
        {action.label}
      </Button>
      {confirmation.dialog}
    </>
  );
}

export interface ConfirmDialogProps {
  open: boolean;
  title: ReactNode;
  /** What confirming leads to. */
  description?: ReactNode;
  /** The record concerned. */
  children?: ReactNode;
  feedback?: ReactNode;
  /** Why the original confirmation no longer applies. */
  invalidated?: string | false;
  confirmLabel: string;
  cancelLabel: string;
  /** Confirming takes something away. */
  destructive?: boolean;
  size?: "sm" | "md";
  /** The confirmed command is running; the dialog stays for its answer. */
  isPending?: boolean;
  /** Keeps it from being confirmed, not from being left. */
  disabled?: boolean;
  finalFocus?: ModalContainerProps["finalFocus"];
  onConfirm(): void;
  onCancel(): void;
  onOpenChangeComplete?(open: boolean): void;
}

/** Asks before a command that cannot be taken back. Focus starts on the way out. */
export function ConfirmDialog({
  open,
  title,
  description,
  children,
  feedback,
  invalidated,
  confirmLabel,
  cancelLabel,
  destructive = false,
  size = "sm",
  isPending = false,
  disabled = false,
  finalFocus,
  onConfirm,
  onCancel,
  onOpenChangeComplete,
}: ConfirmDialogProps) {
  const blocked = disabled || !!invalidated;
  const { cancel, confirm } = useDialogButtonFocus(blocked && !isPending);
  return (
    <AlertDialog
      open={open}
      onOpenChange={(next) => {
        if (!next) onCancel();
      }}
      onOpenChangeComplete={onOpenChangeComplete}
    >
      <AlertDialog.Backdrop isKeyboardDismissDisabled={isPending}>
        <AlertDialog.Container
          size={size}
          initialFocus={cancel}
          finalFocus={finalFocus}
        >
          <AlertDialog.Dialog>
            <AlertDialog.Header>
              {destructive && <AlertDialog.Icon />}
              <AlertDialog.Heading>{title}</AlertDialog.Heading>
            </AlertDialog.Header>
            <AlertDialog.Body
              data-destructive={destructive || undefined}
              {...stylex.props(styles.body)}
            >
              {(invalidated || description) && (
                <AlertDialog.Description
                  aria-live="polite"
                  {...stylex.props(styles.description)}
                >
                  {invalidated || description}
                </AlertDialog.Description>
              )}
              {children}
              {!invalidated && feedback}
            </AlertDialog.Body>
            <AlertDialog.Footer>
              <Button
                ref={cancel}
                variant="tertiary"
                disabled={isPending}
                onClick={onCancel}
              >
                {cancelLabel}
              </Button>
              <Button
                ref={confirm}
                variant={destructive ? "danger" : "primary"}
                disabled={blocked}
                isPending={isPending}
                onClick={onConfirm}
              >
                {confirmLabel}
              </Button>
            </AlertDialog.Footer>
          </AlertDialog.Dialog>
        </AlertDialog.Container>
      </AlertDialog.Backdrop>
    </AlertDialog>
  );
}
