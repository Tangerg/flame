import { useState, type ComponentProps } from "react";
import { InputDialog } from "@/ui/index";
import { useT } from "@/lib/i18n/index";
import { rpcErrorText } from "@/lib/rpcErrors";
import { useProjectsAccess } from "@/features/projects/application/projectsContext";
import { type ProjectSummary } from "@/features/projects/application/projectQueries";
import { type ProjectCreationResult } from "@/features/projects/application/projectCommands";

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
  finalFocus?: ComponentProps<typeof InputDialog>["finalFocus"];
  onClose: () => void;
  onCreated?: (projectId: string) => void;
}) {
  const t = useT();
  const access = useProjectsAccess();
  const [open, setOpen] = useState(true);
  const [name, setName] = useState(project?.name ?? "");
  const [save, setSave] = useState<SaveState>({ kind: "editing" });
  const submit = async () => {
    setSave({ kind: "saving" });
    let createdId: string | undefined;
    try {
      if (project) await access.commands.update(project, { name: name.trim() });
      else {
        const creation =
          save.kind === "unconfirmed"
            ? await save.retry()
            : await access.commands.create(name.trim());
        if (creation.kind === "unconfirmed") {
          setSave(creation);
          return;
        }
        createdId = creation.id;
      }
    } catch (error) {
      setSave({ kind: "editing", error });
      return;
    }
    if (createdId) onCreated?.(createdId);
    setOpen(false);
  };
  const busy = save.kind === "saving";
  const error =
    save.kind === "unconfirmed"
      ? t("projects.create.unconfirmed")
      : "error" in save
        ? (rpcErrorText(save.error) ?? t("projects.error.save"))
        : null;
  return (
    <InputDialog
      open={open}
      title={project ? t("projects.rename.title") : t("projects.create.title")}
      label={t("projects.name")}
      value={name}
      busy={busy}
      dismissible={!busy}
      finalFocus={finalFocus}
      error={error}
      onChange={
        save.kind === "editing"
          ? (value) => {
              setName(value);
              setSave({ kind: "editing" });
            }
          : undefined
      }
      onConfirm={() => void submit()}
      onClose={() => setOpen(false)}
      onOpenChangeComplete={(visible) => {
        if (!visible) onClose();
      }}
      confirmLabel={
        save.kind === "unconfirmed"
          ? t("common.retry")
          : project
            ? t("projects.rename.confirm")
            : t("projects.create.confirm")
      }
      cancelLabel={t("common.cancel")}
    />
  );
}
