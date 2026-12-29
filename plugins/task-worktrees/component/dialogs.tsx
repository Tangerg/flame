import type { ReactNode } from "react";
import type { Translate } from "@flame/component-sdk";
import {
  LiteralField,
  CodeField,
  ConfirmDialog,
  type ConfirmDialogProps,
  FormDialog,
  type FormDialogProps,
} from "@flame/ui";

export interface WorktreeDraft {
  source: string;
  base: string;
  setup: string;
}

/** Why a worktree could not be created, by the field that has to change. */
export type DraftRefusal = Partial<Record<keyof WorktreeDraft, string>>;

export function CreateWorktree({
  t,
  draft,
  onChange,
  creating,
  locked,
  feedback,
  refusal,
  finalFocus,
  onSubmit,
  onClose,
}: {
  t: Translate;
  draft: WorktreeDraft;
  onChange(change: Partial<WorktreeDraft>): void;
  creating: boolean;
  locked: boolean;
  feedback: ReactNode;
  refusal: DraftRefusal | undefined;
  finalFocus: FormDialogProps["finalFocus"];
  onSubmit(): void;
  onClose(): void;
}) {
  return (
    <FormDialog
      open
      title={t("create")}
      feedback={feedback}
      submitLabel={t("createConfirm")}
      // Setup goes on without the dialog.
      cancelLabel={t(creating ? "common.close" : "common.cancel")}
      disabled={locked || !draft.source.trim() || !draft.base.trim()}
      finalFocus={finalFocus}
      onSubmit={onSubmit}
      onClose={onClose}
    >
      <LiteralField
        label={t("sourceField")}
        error={refusal?.source}
        value={draft.source}
        disabled={locked}
        onValueChange={(source) => onChange({ source })}
      />
      <LiteralField
        label={t("baseField")}
        error={refusal?.base}
        value={draft.base}
        disabled={locked}
        onValueChange={(base) => onChange({ base })}
      />
      <CodeField
        label={t("setupField")}
        error={refusal?.setup}
        value={draft.setup}
        disabled={locked}
        rows={2}
        placeholder="npm ci"
        onValueChange={(setup) => onChange({ setup })}
      />
    </FormDialog>
  );
}

export function ReleaseWorktree({
  t,
  name,
  releasing,
  locked,
  invalidated,
  feedback,
  finalFocus,
  onConfirm,
  onClose,
}: {
  t: Translate;
  name: string;
  releasing: boolean;
  locked: boolean;
  invalidated: ConfirmDialogProps["invalidated"];
  feedback: ReactNode;
  finalFocus: ConfirmDialogProps["finalFocus"];
  onConfirm(): void;
  onClose(): void;
}) {
  return (
    <ConfirmDialog
      open
      title={t("releaseTitle", { name })}
      description={t("releaseDescription")}
      confirmLabel={t("release")}
      cancelLabel={t("common.cancel")}
      destructive
      isPending={releasing}
      disabled={locked}
      invalidated={invalidated}
      feedback={feedback}
      finalFocus={finalFocus}
      onConfirm={onConfirm}
      onCancel={onClose}
    />
  );
}
