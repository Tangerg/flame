import { useRef, type ReactNode } from "react";
import { AlertDialog, Button, type ModalContainerProps } from "@flame/ui";
interface ConfirmDialogProps {
  open: boolean;
  onDismiss: () => void;
  onOpenChangeComplete?: (open: boolean) => void;
  title: ReactNode;
  body: ReactNode;
  confirmLabel: string;
  cancelLabel: string;
  destructive?: boolean;
  finalFocus?: ModalContainerProps["finalFocus"];
  onConfirm: () => void;
}

export function ConfirmDialog({
  open,
  onDismiss,
  onOpenChangeComplete,
  title,
  body,
  confirmLabel,
  cancelLabel,
  destructive,
  finalFocus,
  onConfirm,
}: ConfirmDialogProps) {
  const cancel = useRef<HTMLButtonElement>(null);
  return (
    <AlertDialog
      open={open}
      onOpenChange={(next) => {
        if (!next) onDismiss();
      }}
      onOpenChangeComplete={onOpenChangeComplete}
    >
      <AlertDialog.Backdrop isKeyboardDismissDisabled={false}>
        <AlertDialog.Container size="sm" initialFocus={cancel} finalFocus={finalFocus}>
          <AlertDialog.Dialog>
            <AlertDialog.Header>
              <AlertDialog.Icon status={destructive ? "danger" : "accent"} />
              <AlertDialog.Heading>{title}</AlertDialog.Heading>
            </AlertDialog.Header>
            <AlertDialog.Body>
              <AlertDialog.Description>{body}</AlertDialog.Description>
            </AlertDialog.Body>
            <AlertDialog.Footer>
              <Button ref={cancel} variant="tertiary" onClick={onDismiss}>
                {cancelLabel}
              </Button>
              <Button onClick={onConfirm} variant={destructive ? "danger" : "primary"}>
                {confirmLabel}
              </Button>
            </AlertDialog.Footer>
          </AlertDialog.Dialog>
        </AlertDialog.Container>
      </AlertDialog.Backdrop>
    </AlertDialog>
  );
}
