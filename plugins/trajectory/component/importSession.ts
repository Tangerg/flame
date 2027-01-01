import type {
  ClientCommandInvocation,
  WorkbenchContext,
  useTranslator,
} from "@flame/component-sdk";
import {
  createMutationSettler,
  mutationSettlementIsUnknown,
  type MutationPromise,
  type RestorePreview,
  type Restored,
  asSessionId,
  getWorkspace,
  isErrorType,
} from "@flame/runtime-client";
import { parseJSON, isJSONObject } from "@frame/sdk/json";

type ImportContext = Pick<
  WorkbenchContext,
  "runtime" | "track" | "openSession"
>;
type Translate = ReturnType<typeof useTranslator>;

type ImportCommand = MutationPromise<Restored>;
export interface ImportProposal {
  title: string;
  existingTitle?: string;
  /** Where the session will work. */
  folder: string;
  review: RestorePreview;
  /** Earlier imports of the same file whose result never arrived. */
  originals: readonly { id: string; mode: "create" | "replace" }[];
}
export type ImportChoice = "new" | "cancel" | { original: string };
export type ReviewImport = (
  proposal: ImportProposal,
  signal: AbortSignal,
) => Promise<ImportChoice>;

export function createSessionImport(confirm: ReviewImport) {
  let active = false;

  return async (
    context: ImportContext,
    {
      sessionId,
      draftWorkspaceId,
      pickTextFile,
      signal,
    }: ClientCommandInvocation,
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
      let title = t("common.untitledSession");
      try {
        const value = parseJSON(text);
        if (
          !isJSONObject(value) ||
          !isJSONObject(value.session) ||
          typeof value.session.id !== "string"
        ) {
          throw new TypeError("Expected a session archive");
        }
        id = value.session.id;
        if (typeof value.session.title === "string" && value.session.title) {
          title = value.session.title;
        }
      } catch (cause) {
        throw new Error(t("import.notJson"), { cause });
      }
      const runtime = context.runtime;
      const selectedSession = sessionId
        ? await runtime.sessions.get(asSessionId(sessionId), signal)
        : undefined;
      const workspaceId = selectedSession
        ? selectedSession.card.session.workspaceId
        : draftWorkspaceId;
      const workspace = workspaceId
        ? await getWorkspace(runtime, workspaceId, signal)
        : await runtime.workspaces.resolve({ kind: "default" }, signal);
      const { value: file } = await runtime.content.stage(
        {
          purpose: "restore",
          mediaType: "application/json",
          data: new TextEncoder().encode(text),
        },
        signal,
      );
      const target = {
        workspaceId: workspace.id,
        sha256: file.sha256,
      };
      const pending = runtime.history.pendingRestores({
        ...target,
        sessionId: id,
      });
      const current =
        sessionId === id
          ? selectedSession
          : await runtime.sessions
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
      const [blocked] = review.blockedBy;
      if (blocked && !pending.length) {
        throw new Error(t(`import.blocked.${blocked}`));
      }
      const originals = pending.flatMap(({ intent, idempotencyKey }) =>
        intent.kind === "restore"
          ? [{ id: idempotencyKey, mode: intent.mode }]
          : [],
      );
      const choice = await confirm(
        {
          title,
          existingTitle: current
            ? current.card.session.title || t("common.untitledSession")
            : undefined,
          folder: workspace.root.hostPath ?? workspace.root.label,
          review,
          originals,
        },
        signal,
      );
      if (choice === "cancel") return;
      let open: (attempt: AbortSignal) => ImportCommand;
      if (choice === "new") {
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
      if (choice !== "new") return t("import.confirmed");
      return t("import.success", {
        title: session.title || t("common.untitledSession"),
      });
    } finally {
      active = false;
    }
  };
}
