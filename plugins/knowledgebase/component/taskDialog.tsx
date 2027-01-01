import { confirmationIssue, type WorkbenchContext } from "@flame/component-sdk";
import { CorrectDialog } from "./correctDialog";
import type { DialogProps } from "./dialogProps";
import { DeleteDialog, MaterialDialog, MoveDialog } from "./materialDialogs";
import type { Claim, Material } from "./operations";
import { refusalCode } from "./refusals";
import type { Task } from "./tasks";
import type { MaterialReading } from "./useMaterial";
import { AcceptDialog } from "./workDialog";

/** What a task came to, said once its command is carried out. */
export interface Ended {
  kind: "added" | "replaced" | "moved" | "deleted" | "corrected" | "accepted";
  id: string;
}

/** The dialog of a task, which ends with its command. */
export function TaskDialog({
  task,
  reading,
  materials,
  claims,
  context,
  projectId,
  locale,
  onEnd,
  ...dialog
}: DialogProps & {
  task: Task;
  reading: MaterialReading;
  materials: readonly Material[];
  claims: readonly Claim[];
  context: WorkbenchContext;
  projectId: string;
  locale: string;
  /** The reader may have turned to something else before the answer came. */
  onEnd(ended: Ended, isAwaited: boolean): void;
}) {
  const { send } = dialog.command;
  if (task.kind === "accept") {
    const { work, method } = task;
    return (
      <AcceptDialog
        {...dialog}
        work={work}
        method={method ?? work?.method}
        claims={claims}
        onAccept={(acceptance) =>
          void send(
            "acceptWork",
            { project: projectId, ...acceptance },
            ({ id }, isAwaited) => onEnd({ kind: "accepted", id }, isAwaited),
          )
        }
      />
    );
  }
  if (task.kind === "add") {
    return (
      <MaterialDialog
        {...dialog}
        locale={locale}
        onText={(content, isShared) =>
          void send(
            "importText",
            {
              content: {
                ...content,
                id: task.id,
                ...(!isShared && { project: projectId }),
              },
              expectedRevision: 0,
            },
            ({ id }, isAwaited) => onEnd({ kind: "added", id }, isAwaited),
          )
        }
        onPDF={(selection) =>
          void send(
            "importPDF",
            {
              project: projectId,
              id: task.id,
              expectedRevision: 0,
              ...selection,
            },
            ({ id }, isAwaited) => onEnd({ kind: "added", id }, isAwaited),
          )
        }
      />
    );
  }
  const { material } = task;
  const { id, project, revision: expectedRevision } = material;
  const latest = materials.find((item) => item.id === id);
  const refusal = refusalCode(dialog.command.error);
  const invalidated =
    !dialog.command.busy &&
    (!latest ||
    refusal === "retired_document" ||
    (task.kind === "delete" && refusal === "not_found")
      ? dialog.t("material.gone")
      : confirmationIssue(
          dialog.t,
          expectedRevision,
          latest.revision,
          refusal === "revision_conflict",
        ));
  switch (task.kind) {
    case "replace":
      return (
        <MaterialDialog
          {...dialog}
          locale={locale}
          material={material}
          invalidated={invalidated}
          onText={(content) =>
            void send(
              "importText",
              {
                content: { ...content, id, ...(project && { project }) },
                expectedRevision,
              },
              (_, isAwaited) => onEnd({ kind: "replaced", id }, isAwaited),
            )
          }
          onPDF={(selection) =>
            void send(
              "importPDF",
              { project: projectId, id, expectedRevision, ...selection },
              (_, isAwaited) => onEnd({ kind: "replaced", id }, isAwaited),
            )
          }
        />
      );
    case "move":
      return (
        <MoveDialog
          {...dialog}
          context={context}
          projectId={projectId}
          material={material}
          invalidated={invalidated}
          onMove={(targetProject) =>
            void send(
              "move",
              { id, expectedRevision, project: projectId, targetProject },
              (_, isAwaited) => onEnd({ kind: "moved", id }, isAwaited),
            )
          }
        />
      );
    case "delete":
      return (
        <DeleteDialog
          {...dialog}
          material={material}
          invalidated={invalidated}
          onDelete={() =>
            void send("remove", { id, expectedRevision }, (_, isAwaited) =>
              onEnd({ kind: "deleted", id }, isAwaited),
            )
          }
        />
      );
    case "correct":
      return (
        <CorrectDialog
          {...dialog}
          context={context}
          task={task}
          latest={latest}
          reading={reading}
          onSave={(text, base) =>
            void send(
              "correctPage",
              {
                project: projectId,
                id,
                expectedRevision: base,
                page: task.page,
                text,
              },
              (_, isAwaited) => onEnd({ kind: "corrected", id }, isAwaited),
            )
          }
        />
      );
    default:
      return task satisfies never;
  }
}
