import { useRef, type ReactNode } from "react";
import * as stylex from "@stylexjs/stylex";
import { Button } from "./button";
import { AlertDialog, type ModalContainerProps } from "./modal";
import { color } from "./tokens.stylex";

const styles = stylex.create({
  body: { color: color.foreground },
  description: { margin: 0, color: color.muted, textWrap: "pretty" },
});

export interface ConfirmDialogProps {
  open: boolean;
  title: ReactNode;
  /** What confirming leads to. */
  description?: ReactNode;
  /** The record concerned, and what became of the last attempt. */
  children?: ReactNode;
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
  const cancel = useRef<HTMLButtonElement>(null);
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
            <AlertDialog.Body {...stylex.props(styles.body)}>
              {description && (
                <AlertDialog.Description {...stylex.props(styles.description)}>
                  {description}
                </AlertDialog.Description>
              )}
              {children}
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
                variant={destructive ? "danger" : "primary"}
                disabled={disabled}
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
