import {
  type ClientCommandInvocation,
  type ComponentContext,
  type useTranslator,
} from "@flame/component-sdk";
import {
  createMutationSettler,
  mutationSettlementIsUnknown,
  type MutationPromise,
  type SessionArtifact,
} from "@flame/runtime-client";
import { parseJSON } from "@frame/sdk/json";

type ImportContext = Pick<
  ComponentContext,
  "runtime" | "track" | "openSession"
>;
type Translate = ReturnType<typeof useTranslator>;

type ImportCommand = MutationPromise<
  Awaited<ReturnType<ComponentContext["runtime"]["sessions"]["import"]>>
>;

export function createSessionImport() {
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
        let artifact: unknown;
        try {
          artifact = parseJSON(text);
        } catch (cause) {
          throw new Error(t("import.notJson"), { cause });
        }
        open = (attempt) =>
          context.runtime.sessions.import(artifact as SessionArtifact, attempt);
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
