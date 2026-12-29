import { useRef, useState, type ReactNode } from "react";
import * as stylex from "@stylexjs/stylex";
import { Button, type ButtonProps } from "./button";
import { DialogPresence } from "./dialog-presence";
import { useDialogButtonFocus } from "./focus";
import { AlertDialog, type ModalContainerProps } from "./modal";
import { color } from "./tokens.stylex";

const styles = stylex.create({
  body: { color: color.foreground },
  description: { margin: 0, color: color.muted, textWrap: "pretty" },
});

export interface ConfirmButtonProps extends Pick<
  ButtonProps,
  "disabled" | "focusableWhenDisabled" | "isPending" | "size" | "variant"
> {
  label: string;
  title: string;
  description: string;
  cancelLabel: string;
  target: string | number;
  invalidated: string;
  onConfirm(): void;
}

export function ConfirmButton({
  label,
  title,
  description,
  cancelLabel,
  target,
  invalidated,
  onConfirm,
  variant = "ghost",
  ...button
}: ConfirmButtonProps) {
  const trigger = useRef<HTMLButtonElement>(null);
  const [request, setRequest] =
    useState<
      Pick<ConfirmButtonProps, "target" | "title" | "description" | "label">
    >();
  const blocked =
    button.disabled || button.isPending || request?.target !== target;
  return (
    <>
      <Button
        {...button}
        variant={variant}
        ref={trigger}
        aria-haspopup="dialog"
        onClick={() => setRequest({ target, title, description, label })}
      >
        {label}
      </Button>
      <DialogPresence>
        {request && (
          <ConfirmDialog
            open
            destructive
            title={request.title}
            description={request.description}
            confirmLabel={request.label}
            cancelLabel={cancelLabel}
            invalidated={blocked && invalidated}
            finalFocus={trigger}
            onCancel={() => setRequest(undefined)}
            onConfirm={() => {
              if (blocked) return;
              setRequest(undefined);
              onConfirm();
            }}
          />
        )}
      </DialogPresence>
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
