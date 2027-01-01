import { useState } from "react";
import type { Translate } from "@flame/component-sdk";
import {
  ConfirmDialog,
  FormDialog,
  type FormDialogProps,
  FormField,
  Input,
  Notice,
} from "@flame/ui";
import { METHODS } from "../contracts/methods";
import { DialogNotice } from "./notices";
import type { DocumentRead } from "./types";
import type { DeliverablesState } from "./useDeliverables";

export function DocumentDialog({
  state,
  document: { document, revision },
  version,
  action,
  finalFocus,
  onClose,
  t,
}: {
  state: DeliverablesState;
  document: DocumentRead;
  version: string;
  action: "copy" | "remove" | "restore";
  finalFocus: FormDialogProps["finalFocus"];
  onClose(): void;
  t: Translate;
}) {
  const [title, setTitle] = useState(() =>
    t("copy.defaultTitle", { title: document.title }),
  );
  const [sent, setSent] = useState(false);
  const [head] = useState(document.head);
  const options = {
    open: true,
    cancelLabel: t("common.cancel"),
    finalFocus,
    disabled: state.blocked,
    isPending: state.commands.some(
      (command) =>
        command.method === METHODS[action] && command.state === "active",
    ),
  };
  const feedback = <DialogNotice state={state} t={t} />;
  if (action === "restore") {
    const changed = head !== document.head;
    return (
      <ConfirmDialog
        {...options}
        disabled={state.blocked || changed}
        title={t("history.confirm", { title: document.title })}
        description={t("history.restoreHelp")}
        confirmLabel={t("history.restore")}
        onCancel={onClose}
        onConfirm={() => {
          if (changed) return;
          void state.run(
            METHODS.restore,
            { id: document.id, expectedRevision: head, revision: revision.id },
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
        <time dateTime={revision.createdAt}>{version}</time>
        {changed ? (
          <Notice status="warning">{t("history.changed")}</Notice>
        ) : (
          feedback
        )}
      </ConfirmDialog>
    );
  }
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
