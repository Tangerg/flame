import { type ReactNode, type RefObject, useRef } from "react";
import { type Translate } from "@flame/component-sdk";
import { AlertDialog, Button, RecordExcerpt } from "@flame/ui";
import * as token from "@flame/ui/tokens.stylex";
import { type MemoryItem } from "./types";

type DeleteConfirmationProps = {
  item: MemoryItem;
  feedback: ReactNode;
  pending: boolean;
  locked: boolean;
  check?: () => void;
  cancel: () => void;
  confirm: () => void;
  resolveOpener: () => HTMLElement | null;
  resultFocus: RefObject<HTMLElement | null>;
  t: Translate;
};

export function MemoryDeleteConfirmation({
  item,
  feedback,
  pending,
  locked,
  check,
  cancel,
  confirm,
  resolveOpener,
  resultFocus,
  t,
}: DeleteConfirmationProps) {
  const cancelButton = useRef<HTMLButtonElement>(null);
  return (
    <AlertDialog
      open
      onOpenChange={(open) => {
        if (!open) cancel();
      }}
    >
      <AlertDialog.Backdrop
        isDismissable={!locked}
        isKeyboardDismissDisabled={locked}
      >
        <AlertDialog.Container
          size="sm"
          initialFocus={cancelButton}
          // A deleted row takes its menu along, so the result receives focus instead.
          finalFocus={() => (pending ? resultFocus.current : resolveOpener())}
        >
          <AlertDialog.Dialog>
            <AlertDialog.CloseTrigger
              aria-label={t("delete.close")}
              disabled={locked}
            />
            <AlertDialog.Header>
              <AlertDialog.Icon status="danger" />
              <AlertDialog.Heading>{t("delete.title")}</AlertDialog.Heading>
            </AlertDialog.Header>
            <AlertDialog.Body>
              <div style={{ color: token.color.foreground }}>
                <RecordExcerpt>{item.content}</RecordExcerpt>
              </div>
              <AlertDialog.Description>
                {t("delete.notice")}
              </AlertDialog.Description>
              {feedback}
            </AlertDialog.Body>
            <AlertDialog.Footer>
              <Button
                ref={cancelButton}
                variant="tertiary"
                disabled={locked}
                onClick={cancel}
              >
                {t("common.cancel")}
              </Button>
              <Button
                disabled={check ? pending : locked}
                onClick={check ?? confirm}
                variant={check ? "primary" : "danger"}
                isPending={pending}
              >
                {check ? t("feedback.check") : t("delete.confirm")}
              </Button>
            </AlertDialog.Footer>
          </AlertDialog.Dialog>
        </AlertDialog.Container>
      </AlertDialog.Backdrop>
    </AlertDialog>
  );
}
