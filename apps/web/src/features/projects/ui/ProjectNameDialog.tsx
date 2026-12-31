import { useState } from "react";
import { FormDialog, type FormDialogProps, FormField, Input, Notice } from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import { rpcErrorText } from "@/lib/rpcErrors";
import { useProjectsAccess } from "@/features/projects/application/projectsContext";
import type { ProjectSummary } from "@/features/projects/application/projectQueries";
import type { ProjectCreationResult } from "@/features/projects/application/projectCommands";

type SaveState =
  | { kind: "editing"; error?: unknown }
  | { kind: "saving" }
  | Extract<ProjectCreationResult, { kind: "unconfirmed" }>;

export function ProjectNameDialog({
  project,
  finalFocus,
  onClose,
  onCreated,
}: {
  project?: ProjectSummary;
  finalFocus?: FormDialogProps["finalFocus"];
  onClose: () => void;
  onCreated?: (projectId: string) => void;
}) {
  const t = useT();
  const access = useProjectsAccess();
  const [name, setName] = useState(project?.name ?? "");
  const trimmed = name.trim();
  const [save, setSave] = useState<SaveState>({ kind: "editing" });
  const write = async (): Promise<ProjectCreationResult | { kind: "renamed" }> => {
    if (project) {
      await access.commands.update(project, { name: trimmed });
      return { kind: "renamed" };
    }
    return save.kind === "unconfirmed" ? save.retry() : access.commands.create(trimmed);
  };
  const submit = async () => {
    setSave({ kind: "saving" });
    const outcome = await write().catch((error: unknown) => ({ kind: "editing" as const, error }));
    if (outcome.kind === "editing" || outcome.kind === "unconfirmed") {
      setSave(outcome);
      return;
    }
    if (outcome.kind === "created") onCreated?.(outcome.id);
    onClose();
  };
  return (
    <FormDialog
      open
      title={t(project ? "projects.rename.title" : "projects.create.title")}
      feedback={
        save.kind === "unconfirmed" ? (
          <Notice status="warning">{t("projects.create.unconfirmed")}</Notice>
        ) : (
          "error" in save && (
            <Notice status="danger">
              {rpcErrorText(t, save.error) ?? t("projects.error.save")}
            </Notice>
          )
        )
      }
      submitLabel={t(
        save.kind === "unconfirmed"
          ? "common.retry"
          : project
            ? "projects.rename.confirm"
            : "projects.create.confirm",
      )}
      cancelLabel={t("common.cancel")}
      isPending={save.kind === "saving"}
      disabled={!trimmed || trimmed === project?.name}
      finalFocus={finalFocus}
      onSubmit={() => void submit()}
      onClose={onClose}
    >
      <FormField label={t("projects.name")}>
        <Input
          value={name}
          disabled={save.kind === "saving"}
          readOnly={save.kind === "unconfirmed"}
          onChange={(event) => {
            setName(event.target.value);
            setSave({ kind: "editing" });
          }}
          autoComplete="off"
          spellCheck={false}
          autoCorrect="off"
          autoCapitalize="none"
        />
      </FormField>
    </FormDialog>
  );
}
