import type { WorkbenchContext } from "@flame/component-sdk";
import type { DialogProps } from "./dialogProps";
import {
  CorrectDialog,
  DeleteDialog,
  MaterialDialog,
  MoveDialog,
} from "./materialDialogs";
import type { Claim, Material } from "./operations";
import type { Task } from "./tasks";
import { AcceptDialog } from "./workDialog";

/** What a task came to, said once its command is carried out. */
export interface Ended {
  kind: "added" | "replaced" | "moved" | "deleted" | "corrected" | "accepted";
  id: string;
}

/** The dialog of a task, which ends with its command. */
export function TaskDialog({
  task,
  materials,
  claims,
  context,
  projectId,
  locale,
  onEnd,
  ...dialog
}: DialogProps & {
  task: Task;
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
        method={method}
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
  if (task.kind === "add")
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
  // One that is gone already may be what the unanswered command has come to.
  const material =
    materials.find(({ id }) => id === task.material.id) ?? task.material;
  const { id, project, revision: expectedRevision } = material;
  switch (task.kind) {
    case "replace":
      return (
        <MaterialDialog
          {...dialog}
          locale={locale}
          material={material}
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
          {...task}
          material={material}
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
  }
}
