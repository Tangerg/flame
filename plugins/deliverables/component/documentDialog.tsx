import { useState, type RefObject } from "react";
import type { Translate } from "@flame/component-sdk";
import { ConfirmDialog, FormDialog, FormField, Input } from "@flame/ui";
import { METHODS } from "../contracts/methods";
import { DialogNotice } from "./notices";
import type { DocumentRead } from "./types";
import type { DeliverablesState } from "./useDeliverables";

export function DocumentDialog({
  state,
  document: { document, revision },
  action,
  menu,
  onClose,
  t,
}: {
  state: DeliverablesState;
  document: DocumentRead;
  action: "copy" | "remove";
  menu: RefObject<HTMLButtonElement | null>;
  onClose(): void;
  t: Translate;
}) {
  const [title, setTitle] = useState(() =>
    t("copy.defaultTitle", { title: document.title }),
  );
  const [sent, setSent] = useState(false);
  const options = {
    open: true,
    cancelLabel: t("common.cancel"),
    finalFocus: menu,
    disabled: state.blocked,
    isPending: state.commands.some(
      (command) =>
        command.method === METHODS[action] && command.state === "active",
    ),
  };
  const feedback = <DialogNotice state={state} t={t} />;
  if (action === "remove") {
    return (
      <ConfirmDialog
        {...options}
        destructive
        title={t("remove.confirmation", { title: document.title })}
        description={t("remove.help")}
        confirmLabel={t("common.delete")}
        onCancel={onClose}
        onConfirm={() =>
          void state.run(
            METHODS.remove,
            { id: document.id, expectedRevision: revision.id },
            () => {
              onClose();
              state.clearSelection({ id: document.id, revision: revision.id });
            },
          )
        }
      >
        {feedback}
      </ConfirmDialog>
    );
  }
  return (
    <FormDialog
      {...options}
      resumeOnShow
      title={t("copy.title")}
      submitLabel={t("copy.action")}
      feedback={feedback}
      onClose={onClose}
      onSubmit={() => {
        setSent(true);
        if (!title.trim()) return;
        void state.run(
          METHODS.copy,
          { id: document.id, revision: revision.id, title: title.trim() },
          (value) => {
            onClose();
            state.selectRevision(value, {
              id: document.id,
              revision: revision.id,
            });
          },
        );
      }}
    >
      <FormField
        label={t("copy.name")}
        error={sent && !title.trim() ? t("author.titleRequired") : undefined}
      >
        <Input
          value={title}
          required
          disabled={state.blocked}
          onChange={(event) => setTitle(event.target.value)}
        />
      </FormField>
    </FormDialog>
  );
}
