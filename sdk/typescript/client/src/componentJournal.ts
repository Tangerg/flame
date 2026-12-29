import { canonicalJSON } from "@frame/sdk/json";
import type { ComponentRef, CommandLookup } from "@flame/runtime-client/wire";
import { verifyCommandReceipt } from "./commandResult";
import { mutationEntryKey, type MutationJournalStorage } from "./durableMutationJournal";
import { commandMethod, decodeJournalEntry, mutationIdentity } from "./mutationJournalEntry";
import {
  MutationJournalOwnershipError,
  MutationJournalStorageError,
} from "./mutationJournalErrors";
import { checkRequest } from "./request";
import type { Methods } from "./methods";

const hostPrefix = (scope: string) => `component:${encodeURIComponent(scope)}:`;
const sourcePrefix = (scope: string, source: ComponentRef) =>
  hostPrefix(scope) +
  encodeURIComponent(
    canonicalJSON({
      installationId: source.installationId,
      release: source.release,
      componentId: source.componentId,
      contextDigest: source.contextDigest,
    }),
  ) +
  ":";

export function componentStorage(
  storage: MutationJournalStorage,
  scope: string,
  source: () => ComponentRef,
): MutationJournalStorage {
  const prefix = () => sourcePrefix(scope, source());
  return {
    get: (key) => storage.get(prefix() + key),
    set: (key, value) => storage.set(prefix() + key, value),
    remove: (key) => storage.remove(prefix() + key),
    keys: () => {
      const base = prefix();
      return storage
        .keys()
        .filter((key) => key.startsWith(base))
        .map((key) => key.slice(base.length));
    },
    subscribe: (notify) => storage.subscribe?.(notify) ?? (() => {}),
  };
}

export interface PendingComponentCommand {
  readonly component: ComponentRef;
  readonly namespace: string;
  readonly idempotencyKey: string;
  readonly method: string;
  readonly operation?: string;
  check(signal?: AbortSignal): Promise<{ evidence: CommandLookup; acknowledge?: () => void }>;
}

/**
 * The store owner can verify an earlier decision without resuming the
 * component, acquiring its capabilities, or exposing the command body.
 */
export function componentCommands(
  storage: MutationJournalStorage | undefined,
  scope: () => string | undefined,
  commands: Methods["commands"],
) {
  return {
    subscribe: (notify: () => void) => storage?.subscribe?.(notify) ?? (() => {}),
    pending(): PendingComponentCommand[] {
      const owner = scope();
      if (!owner || !storage) return [];
      const prefix = hostPrefix(owner);
      return storage
        .keys()
        .filter((key) => key.startsWith(prefix))
        .flatMap((key) => {
          const at = key.indexOf(":", prefix.length);
          const raw = storage.get(key);
          if (raw === undefined) return [];
          const entry = decodeJournalEntry(raw);
          if (at < 0 || !entry) {
            throw new MutationJournalStorageError("Invalid component command record");
          }
          const { namespace, idempotencyKey, command } = entry;
          const query = checkRequest("commands.get", {
            key: idempotencyKey,
            includeResult: false,
            component: JSON.parse(decodeURIComponent(key.slice(prefix.length, at))),
          });
          const component = query.component!;
          if (key !== sourcePrefix(owner, component) + mutationEntryKey(entry)) {
            throw new MutationJournalStorageError("Component command location changed");
          }
          const method = commandMethod(command);
          const binding = command.kind === "plugin" ? command.binding : undefined;
          const requireOriginal = () => {
            const current = decodeJournalEntry(storage.get(key));
            if (
              scope() !== owner ||
              !current ||
              canonicalJSON(mutationIdentity(current)) !== canonicalJSON(mutationIdentity(entry))
            ) {
              throw new MutationJournalOwnershipError(
                "Original component command is no longer pending here",
              );
            }
          };
          return [
            {
              component: { ...component },
              namespace,
              idempotencyKey,
              method,
              operation: binding?.operation,
              async check(signal?: AbortSignal) {
                requireOriginal();
                const evidence = await commands.get(query, signal);
                if (
                  evidence.key !== idempotencyKey ||
                  evidence.decision ||
                  (evidence.state === "accepted" && !evidence.receipt)
                ) {
                  throw new MutationJournalOwnershipError("Invalid component command evidence");
                }
                if (evidence.receipt) {
                  verifyCommandReceipt(
                    evidence.receipt,
                    method,
                    idempotencyKey,
                    namespace,
                    binding,
                  );
                }
                const settled =
                  evidence.state === "rejected" ||
                  evidence.state === "retired" ||
                  (evidence.state === "accepted" &&
                    (evidence.outcome === "done" || evidence.outcome === "failed"));
                return {
                  evidence,
                  acknowledge: settled
                    ? () => {
                        requireOriginal();
                        storage.remove(key);
                      }
                    : undefined,
                };
              },
            },
          ];
        });
    },
  };
}
