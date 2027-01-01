import type { Translate } from "@flame/component-sdk";
import {
  ConfirmDialog,
  type ConfirmDialogProps,
  DialogPresence,
} from "@flame/ui";

/** Asks before what is on screen goes to the agent. */
export function ShareDialog({
  open,
  title,
  description,
  finalFocus,
  onCancel,
  onShare,
  t,
}: Pick<
  ConfirmDialogProps,
  "open" | "title" | "description" | "finalFocus" | "onCancel"
> & {
  onShare(): void;
  t: Translate;
}) {
  return (
    <DialogPresence>
      {open && (
        <ConfirmDialog
          open
          title={title}
          description={description}
          confirmLabel={t("share")}
          cancelLabel={t("common.cancel")}
          finalFocus={finalFocus}
          onCancel={onCancel}
          onConfirm={onShare}
        />
      )}
    </DialogPresence>
  );
}
