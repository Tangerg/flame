import { useRef, type ReactElement, type ReactNode } from "react";
import { firstEditableControl, FORM_FIELD_CONTROL } from "./form-attempt";
import { Modal, type ModalContainerProps } from "./modal";
import type { OverlayFocus } from "./overlay";

export type ContentDialogProps = {
  title: string;
  closeLabel: string;
  children: ReactNode;
  size?: ModalContainerProps["size"];
  finalFocus?: OverlayFocus;
  isDismissable?: boolean;
} & (
  | { trigger: ReactElement; open?: never; onClose?: never }
  | { trigger?: never; open: boolean; onClose(): void }
);

export function ContentDialog({
  title,
  closeLabel,
  children,
  size,
  finalFocus,
  isDismissable = false,
  trigger,
  open,
  onClose,
}: ContentDialogProps) {
  const popup = useRef<HTMLDivElement>(null);
  return (
    <Modal
      open={open}
      onOpenChange={(next) => {
        if (!next) onClose?.();
      }}
    >
      {trigger && <Modal.Trigger>{trigger}</Modal.Trigger>}
      <Modal.Backdrop isDismissable={isDismissable}>
        <Modal.Container
          ref={popup}
          size={size}
          initialFocus={(by) =>
            by === "touch"
              ? popup.current
              : (firstEditableControl(popup.current, FORM_FIELD_CONTROL) ??
                popup.current)
          }
          finalFocus={finalFocus}
        >
          <Modal.Dialog>
            <Modal.CloseTrigger aria-label={closeLabel} />
            <Modal.Header>
              <Modal.Heading>{title}</Modal.Heading>
            </Modal.Header>
            <Modal.Body>{children}</Modal.Body>
          </Modal.Dialog>
        </Modal.Container>
      </Modal.Backdrop>
    </Modal>
  );
}
