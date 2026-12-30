import * as stylex from "@stylexjs/stylex";
import { useId, useRef, type ReactNode, type RefObject } from "react";
import { Button } from "../basic/button";
import { Modal, type ModalContainerProps } from "../basic/modal";
import { Notice } from "../basic/notice";
import { scrollReaderWithLocalArrow } from "../reader-selection";
import { RecordBody } from "../basic/records";
import { color, layout, space, type } from "../tokens.stylex";

const styles = stylex.create({
  feedback: { marginBlockStart: space.s3 },
  body: {
    color: color.foreground,
    gap: layout.contentGap,
    overscrollBehavior: "contain",
    scrollPaddingBlock: space.s2,
  },
  source: {
    margin: 0,
    color: color.muted,
    overflowWrap: "anywhere",
    whiteSpace: "pre-wrap",
  },
});

export interface ReaderDialogProps {
  open: boolean;
  title: string;
  closeLabel: string;
  onClose(): void;
  children: ReactNode;
  source?: string;
  size?: "md" | "lg" | "xl";
  bodyRef?: RefObject<HTMLDivElement | null>;
  finalFocus?: ModalContainerProps["finalFocus"];
  action?: {
    label: string;
    onClick(): void;
    failure?: string;
  };
}

export function ReaderDialog({
  open,
  title,
  closeLabel,
  onClose,
  children,
  source,
  size = "md",
  bodyRef,
  finalFocus,
  action,
}: ReaderDialogProps) {
  const localBody = useRef<HTMLDivElement>(null);
  const body = bodyRef ?? localBody;
  const failureId = useId();
  return (
    <Modal
      open={open}
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
    >
      <Modal.Backdrop>
        <Modal.Container
          size={size}
          initialFocus={body}
          finalFocus={finalFocus}
        >
          <Modal.Dialog>
            {!action && <Modal.CloseTrigger aria-label={closeLabel} />}
            <Modal.Header>
              <Modal.Heading>{title}</Modal.Heading>
            </Modal.Header>
            <Modal.Body
              ref={body}
              tabIndex={0}
              role="region"
              aria-label={title}
              data-focus-inset=""
              onKeyDown={(event) => {
                if (event.target === event.currentTarget) {
                  scrollReaderWithLocalArrow(event);
                }
              }}
              {...stylex.props(styles.body, type.uiMd)}
            >
              {source && (
                <p data-copyable="" {...stylex.props(styles.source, type.uiSm)}>
                  {source}
                </p>
              )}
              {typeof children === "string" ? (
                <RecordBody>{children}</RecordBody>
              ) : (
                children
              )}
            </Modal.Body>
            {action?.failure && (
              <Notice
                id={failureId}
                status="danger"
                {...stylex.props(styles.feedback)}
              >
                {action.failure}
              </Notice>
            )}
            {action && (
              <Modal.Footer>
                <Button variant="tertiary" onClick={onClose}>
                  {closeLabel}
                </Button>
                <Button
                  variant="primary"
                  aria-describedby={action.failure ? failureId : undefined}
                  onClick={action.onClick}
                >
                  {action.label}
                </Button>
              </Modal.Footer>
            )}
          </Modal.Dialog>
        </Modal.Container>
      </Modal.Backdrop>
    </Modal>
  );
}
