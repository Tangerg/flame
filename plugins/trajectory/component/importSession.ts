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
export type OriginalImport = {
  id: string;
  mode: "create" | "replace";
  historyId?: string;
};
export type ImportChoice = "new" | "cancel" | { original: string };
export type ReviewImport = (
  review: RestorePreview,
  workspace: string,
  signal: AbortSignal,
  originals: readonly OriginalImport[],
) => Promise<ImportChoice>;

export function createSessionImport(confirm: ReviewImport) {
  let active = false;

  return async (
    context: ImportContext,
    { pickTextFile, signal }: ClientCommandInvocation,
    t: Translate,
  ) => {
    if (active) return;
    active = true;
    try {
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
      const pending = runtime.history.pendingRestores({
        ...target,
        sessionId: id,
      });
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
      if (review.blockedBy.length && !pending.length)
        throw new Error(
          t("import.blocked", { reason: review.blockedBy.join(", ") }),
        );
      const originals = pending.flatMap<OriginalImport>(
        ({ intent, idempotencyKey }) =>
          intent.kind === "restore"
            ? [
                {
                  id: idempotencyKey,
                  mode: intent.mode,
                  historyId: intent.existing?.historyId,
                },
              ]
            : [],
      );
      const choice = await confirm(
        review,
        workspace.hostPath,
        signal,
        originals,
      );
      if (choice === "cancel") return;
      let open: (attempt: AbortSignal) => ImportCommand;
      if (choice === "new") {
        if (review.blockedBy.length)
          throw new Error(
            t("import.blocked", { reason: review.blockedBy.join(", ") }),
          );
        open = (attempt) => runtime.history.restore(review, attempt);
      } else {
        const original = pending.find(
          (command) => command.idempotencyKey === choice.original,
        );
        if (!original) throw new Error(t("import.unconfirmed"));
        open = original.recover;
      }
      signal.throwIfAborted();
      const settler = createMutationSettler();
      let imported: Awaited<ImportCommand>;
      try {
        imported = await context.track((reading) =>
          settler.settle(open, {
            parent: reading,
          }),
        );
      } catch (cause) {
        if (mutationSettlementIsUnknown(cause)) {
          throw new Error(t("import.unconfirmed"), { cause });
        }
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
