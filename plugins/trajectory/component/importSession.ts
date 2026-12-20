import {
  type ClientCommandInvocation,
  type ComponentContext,
  type useTranslator,
} from "@flame/component-sdk";
import {
  createMutationSettler,
  mutationSettlementIsUnknown,
  type MutationPromise,
  type RestorePreview,
  type Restored,
  asSessionId,
  isErrorType,
} from "@flame/runtime-client";
import { parseJSON, isJSONObject } from "@frame/sdk/json";

type ImportContext = Pick<
  ComponentContext,
  "runtime" | "track" | "openSession" | "workspace"
>;
type Translate = ReturnType<typeof useTranslator>;

type ImportCommand = MutationPromise<Restored>;
export type ReviewImport = (
  review: RestorePreview,
  workspace: string,
  signal: AbortSignal,
) => Promise<boolean>;

export function createSessionImport(confirm: ReviewImport) {
  let active = false;
  let pending: { context: ImportContext; command: ImportCommand } | undefined;

  return async (
    context: ImportContext,
    { pickTextFile, signal }: ClientCommandInvocation,
    t: Translate,
  ) => {
    if (active) return;
    active = true;
    try {
      const original =
        pending?.context === context ? pending.command : undefined;
      let open: (attempt: AbortSignal) => ImportCommand;
      if (original) {
        open = (attempt) => original.retry({ signal: attempt });
      } else {
        const text = await pickTextFile("application/json,.json").catch(
          (cause: unknown) => {
            throw new Error(t("import.readFailed"), { cause });
          },
        );
        if (text === null) return;
        let id: string;
        try {
          const value = parseJSON(text);
          if (
            !isJSONObject(value) ||
            !isJSONObject(value.session) ||
            typeof value.session.id !== "string"
          )
            throw new TypeError("Expected a session archive");
          id = value.session.id;
        } catch (cause) {
          throw new Error(t("import.notJson"), { cause });
        }
        const runtime = context.runtime;
        let workspace = context.workspace;
        if (!workspace) {
          const { id, root } = await runtime.workspaces.resolve(
            { kind: "default" },
            signal,
          );
          workspace = {
            workspaceId: id,
            hostPath: root.hostPath ?? root.label,
          };
        }
        const { value: file } = await runtime.content.stage(
          {
            key: crypto.randomUUID(),
            purpose: "restore",
            mediaType: "application/json",
            data: new TextEncoder().encode(text),
          },
          signal,
        );
        const target = {
          workspaceId: workspace.workspaceId,
          sha256: file.sha256,
        };
        const recover = runtime.history.pendingRestore(target);
        if (recover) {
          open = recover;
        } else {
          const current = await runtime.sessions
            .get(asSessionId(id), signal)
            .catch((error: unknown) => {
              if (isErrorType(error, "not_found")) return undefined;
              throw error;
            });
          const existing = current
            ? { sessionId: id, historyId: current.card.session.historyId }
            : undefined;
          const review = await runtime.history.previewRestore(
            {
              ...target,
              ref: file.ref,
              mode: existing ? "replace" : "create",
              existing,
            },
            signal,
          );
          if (review.blockedBy.length)
            throw new Error(
              t("import.blocked", { reason: review.blockedBy.join(", ") }),
            );
          if (!(await confirm(review, workspace.hostPath, signal))) return;
          open = (attempt) => runtime.history.restore(review, attempt);
        }
      }
      signal.throwIfAborted();
      const settler = createMutationSettler();
      let imported: Awaited<ImportCommand>;
      try {
        imported = await context.track((reading) =>
          settler.settle(open, {
            parent: reading,
            onCommand: (command) => {
              pending = { context, command };
            },
          }),
        );
        pending = undefined;
      } catch (cause) {
        if (mutationSettlementIsUnknown(cause)) {
          throw new Error(t("import.unconfirmed"), { cause });
        }
        pending = undefined;
        throw new Error(t("import.failed"), { cause });
      } finally {
        settler.dispose();
      }
      signal.throwIfAborted();
      const { session } = imported;
      try {
        await context.openSession?.(session.id, { refreshHistory: true });
      } catch (cause) {
        throw new Error(t("import.refreshFailed"), { cause });
      }
      return t("import.success", {
        title: session.title || t("import.untitled"),
      });
    } finally {
      active = false;
    }
  };
}
