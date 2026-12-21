import type { CallPluginRequest } from "@flame/runtime-client/wire";
import type { WireMethodName } from "@flame/runtime-client/methods";
import { checkRequest, type PluginDeliveryMethod } from "./request";
import { canonicalJSON, cloneJSON } from "@frame/sdk/json";
import { isIdempotencyKey } from "./idempotencyKey";
import {
  type CapturedPluginCommand,
  type ReviewIntent,
  type JournalMethod,
  type DurableMutationIdentity,
  type JournalEntry,
  MAX_IDENTITY_LENGTH,
  type MutationKey,
  type PendingRuntimeCommand,
  type PluginCommandInput,
  captureJournalCommand,
  decodeJournalEntry,
  fingerprintCommand,
  matchesCommand,
  mutationIdentity,
  pluginBindingForIntent,
  runtimeCommandMethod,
  validText,
} from "./mutationJournalEntry";
import {
  MutationJournalCapacityError,
  MutationJournalError,
  MutationJournalOwnershipError,
  MutationJournalScopeUnavailableError,
  MutationJournalStorageError,
} from "./mutationJournalErrors";

const MAX_ENTRIES = 256;

const ENTRY_PREFIX = "command:";

// Serialized stores must preserve exact JSON values with parseJSON/stringifyJSON.
export interface MutationJournalStorage {
  get(key: string): unknown;
  set(key: string, value: unknown): void;
  remove(key: string): void;
  keys(): string[];
  subscribe?(notify: () => void): () => void;
}

export interface MutationJournalScope {
  namespace: string;
  receiptMs: number;
}

export type DispatchPhase = "initial" | "replay";

type IsClaimed = (key: MutationKey) => boolean;

export interface DurableMutationJournal {
  requireScope(): MutationJournalScope;
  subscribe(notify: () => void): () => void;
  matchesPluginCommandIntent(identity: DurableMutationIdentity, intent: string): boolean;
  findPluginCommand(
    namespace: string,
    method: PluginDeliveryMethod,
    intent: string,
    input: PluginCommandInput,
    claimed: IsClaimed,
  ): CapturedPluginCommand | undefined;
  stagePluginCommand(
    namespace: string,
    method: PluginDeliveryMethod,
    intent: string,
    request: CallPluginRequest,
    claimed: IsClaimed,
  ): CapturedPluginCommand;
  pendingEntries(): JournalEntry[];
  recoverRuntimeCommand(command: PendingRuntimeCommand, params: unknown): DurableMutationIdentity;
  reserve(
    method: JournalMethod,
    params: unknown,
    requestedKey: string | undefined,
    claimed: IsClaimed,
    reviewIntent?: ReviewIntent,
  ): DurableMutationIdentity;
  authorizeDispatch(identity: DurableMutationIdentity): string;
  markDispatched(identity: DurableMutationIdentity): DispatchPhase;
  lookup(identity: DurableMutationIdentity): {
    namespace: string;
    delivery: JournalEntry["delivery"] | undefined;
  };
  withdrawBeforeDispatch(identity: DurableMutationIdentity): (() => void) | undefined;
  settle(identity: DurableMutationIdentity): void;
}

export interface DurableMutationJournalOptions {
  storage: MutationJournalStorage;
  scope: () => MutationJournalScope | null | undefined;
  now: () => number;
  admitNewCommand(method: WireMethodName, params: unknown): void;
}

function storageError(message: string, cause?: unknown): MutationJournalStorageError {
  if (cause instanceof MutationJournalStorageError) return cause;
  return new MutationJournalStorageError(message, cause === undefined ? undefined : { cause });
}

function storeEntryPrefix(namespace: string): string {
  return `${ENTRY_PREFIX}${encodeURIComponent(namespace)}:`;
}

export function mutationEntryKey({ namespace, idempotencyKey }: MutationKey): string {
  return storeEntryPrefix(namespace) + encodeURIComponent(idempotencyKey);
}

function validScope(scope: MutationJournalScope | null | undefined): scope is MutationJournalScope {
  if (!scope) return false;
  return (
    validText(scope.namespace, MAX_IDENTITY_LENGTH) &&
    Number.isSafeInteger(scope.receiptMs) &&
    scope.receiptMs > 0
  );
}

function sameReview(left: ReviewIntent, right: ReviewIntent) {
  const target = (intent: ReviewIntent) =>
    intent.kind === "restore" ? intent : { ...intent, handoff: false };
  return canonicalJSON(target(left)) === canonicalJSON(target(right));
}

function readKeys(storage: MutationJournalStorage): string[] {
  try {
    const keys = storage.keys();
    if (!Array.isArray(keys) || keys.some((key) => typeof key !== "string")) {
      throw new TypeError("storage returned invalid keys");
    }
    return [...new Set(keys)];
  } catch (error) {
    throw storageError("Runtime mutation journal keys are unavailable", error);
  }
}

// Storage adapters may retain objects. Capture at their boundary so a record and
// the active identity cannot advance each other through a shared reference.
function readValue(storage: MutationJournalStorage, key: string): unknown {
  try {
    return cloneJSON(storage.get(key));
  } catch (error) {
    throw storageError(`Runtime mutation journal record is unreadable: ${key}`, error);
  }
}

function persistValue(storage: MutationJournalStorage, key: string, value: unknown): void {
  try {
    storage.set(key, cloneJSON(value));
  } catch (error) {
    throw storageError(`Runtime mutation journal record was not persisted: ${key}`, error);
  }
}

function removeValue(storage: MutationJournalStorage, key: string): void {
  try {
    storage.remove(key);
  } catch (error) {
    throw storageError(`Runtime mutation journal record was not removed: ${key}`, error);
  }
}

function readEntry(storage: MutationJournalStorage, key: string): JournalEntry | undefined {
  const value = readValue(storage, key);
  if (value === undefined) return undefined;
  const entry = decodeJournalEntry(value);
  if (!entry || mutationEntryKey(entry) !== key)
    throw storageError(`Runtime mutation journal entry is corrupted: ${key}`);
  return entry;
}

function loadEntries(storage: MutationJournalStorage, namespace: string): JournalEntry[] {
  const prefix = storeEntryPrefix(namespace);
  return readKeys(storage)
    .filter((key) => key.startsWith(prefix))
    .flatMap((key) => {
      const entry = readEntry(storage, key);
      return entry === undefined ? [] : [entry];
    });
}

function selectPluginCommand(
  entries: readonly JournalEntry[],
  method: PluginDeliveryMethod,
  intent: string,
  input: PluginCommandInput,
  claimed: IsClaimed,
): CapturedPluginCommand | undefined {
  const matches = entries.flatMap((entry) => {
    const binding = pluginBindingForIntent(entry, intent);
    return binding === undefined ? [] : [{ entry, binding }];
  });
  if (matches.length > 1)
    throw new MutationJournalOwnershipError(
      "plugin command intent names multiple unresolved commands",
    );
  const match = matches[0];
  if (!match) return undefined;
  const { entry, binding } = match;
  const candidate = checkRequest(method, {
    ...binding,
    operation: input.operation,
    input: input.input,
  });
  if (!matchesCommand(entry, method, candidate))
    throw new MutationJournalOwnershipError(
      "plugin command intent requires its original contract and input",
    );
  if (claimed(entry))
    throw new MutationJournalOwnershipError(
      "plugin command intent is already owned by an active command",
    );
  return { identity: mutationIdentity(entry), request: candidate };
}

export function openDurableMutationJournal(
  options: DurableMutationJournalOptions,
): DurableMutationJournal {
  const persistEntry = (entry: JournalEntry) =>
    persistValue(options.storage, mutationEntryKey(entry), entry);

  const reserveEntry = (identity: DurableMutationIdentity): JournalEntry => {
    const entry: JournalEntry = { ...identity, delivery: "reserved" };
    persistEntry(entry);
    return entry;
  };

  const removeEntry = (entry: JournalEntry) =>
    removeValue(options.storage, mutationEntryKey(entry));

  const readReservedEntry = (identity: DurableMutationIdentity): JournalEntry | undefined => {
    const persisted = readEntry(options.storage, mutationEntryKey(identity));
    if (persisted && canonicalJSON(mutationIdentity(persisted)) !== canonicalJSON(identity)) {
      throw new MutationJournalOwnershipError(
        "Runtime mutation identity no longer names the reserved command",
      );
    }
    return persisted;
  };

  const availableScope = () => {
    const scope = options.scope();
    return validScope(scope) ? scope : undefined;
  };

  const requireScope = () => {
    const scope = availableScope();
    if (!scope) {
      throw new MutationJournalScopeUnavailableError(
        "Runtime mutation store identity is temporarily unavailable",
      );
    }
    return scope;
  };

  const expired = (identity: DurableMutationIdentity, scope: MutationJournalScope) =>
    Math.min(identity.expiresAt, identity.createdAt + scope.receiptMs) <= options.now();

  const validateScope = (identity: DurableMutationIdentity, scope: MutationJournalScope) => {
    if (identity.namespace !== scope.namespace) {
      throw new MutationJournalOwnershipError(
        "Runtime mutation identity belongs to a replaced Runtime store",
      );
    }
  };
  const validateIdentity = (identity: DurableMutationIdentity, scope: MutationJournalScope) => {
    validateScope(identity, scope);
    if (expired(identity, scope)) {
      throw new MutationJournalError("Runtime mutation identity expired before delivery");
    }
  };

  const dispatchEntry = (identity: DurableMutationIdentity): JournalEntry => {
    validateIdentity(identity, requireScope());
    const entry = readReservedEntry(identity);
    if (!entry)
      throw new MutationJournalOwnershipError("Runtime command has no reserved journal entry");
    return entry;
  };

  const createEntry = (
    method: JournalMethod,
    params: unknown,
    scope: MutationJournalScope,
    idempotencyKey: string,
    intent: string | ReviewIntent | null = null,
  ) => {
    const createdAt = options.now();
    const salt = crypto.randomUUID();
    const command = captureJournalCommand(method, params, salt, intent);
    if (method !== "content.stage") options.admitNewCommand(method, params);
    return reserveEntry({
      salt,
      namespace: scope.namespace,
      fingerprint: fingerprintCommand(salt, method, params),
      idempotencyKey,
      createdAt,
      expiresAt: createdAt + scope.receiptMs,
      command,
    });
  };

  return {
    requireScope,
    subscribe: (notify) => options.storage.subscribe?.(notify) ?? (() => {}),
    matchesPluginCommandIntent(identity, intent) {
      if (!validText(intent, MAX_IDENTITY_LENGTH))
        throw new MutationJournalError("plugin command intent is invalid");
      const entry = readReservedEntry(identity);
      return entry !== undefined && pluginBindingForIntent(entry, intent) !== undefined;
    },
    findPluginCommand(namespace, method, intent, input, claimed) {
      if (!validText(intent, MAX_IDENTITY_LENGTH))
        throw new MutationJournalError("plugin command intent is invalid");
      return selectPluginCommand(
        loadEntries(options.storage, namespace),
        method,
        intent,
        input,
        claimed,
      );
    },
    stagePluginCommand(namespace, method, intent, request, claimed) {
      const scope = requireScope();
      if (scope.namespace !== namespace)
        throw new MutationJournalOwnershipError(
          "plugin command was prepared for a replaced Runtime store",
        );
      request = checkRequest(method, cloneJSON(request));
      const entries = loadEntries(options.storage, namespace);
      const original = selectPluginCommand(entries, method, intent, request, claimed);
      if (original) return original;
      if (entries.length >= MAX_ENTRIES)
        throw new MutationJournalCapacityError("Runtime mutation journal capacity is exhausted");
      const entry = createEntry(method, request, scope, crypto.randomUUID(), intent);
      return { identity: mutationIdentity(entry), request };
    },
    pendingEntries() {
      const scope = availableScope();
      return scope ? loadEntries(options.storage, scope.namespace) : [];
    },
    recoverRuntimeCommand(command, params) {
      if (!isIdempotencyKey(command.idempotencyKey)) {
        throw new MutationJournalError("Runtime mutation key is invalid");
      }
      const entry = readEntry(options.storage, mutationEntryKey(command));
      if (
        !entry ||
        runtimeCommandMethod(entry.command) !== command.method ||
        !matchesCommand(entry, command.method, params)
      ) {
        throw new MutationJournalOwnershipError(
          "Runtime command does not match a retained journal entry",
        );
      }
      return mutationIdentity(entry);
    },
    reserve(method, params, requestedKey, claimed, reviewIntent) {
      if (requestedKey !== undefined && !isIdempotencyKey(requestedKey)) {
        throw new MutationJournalError("Runtime mutation key is invalid");
      }
      // These records are unresolved evidence, not a cache of completed receipts.
      // Neither expiry nor replacement of the serving store settles their outcome.
      const scope = requireScope();
      const entries = loadEntries(options.storage, scope.namespace);
      let entry: JournalEntry | undefined;
      if (requestedKey !== undefined) {
        entry = entries.find((pending) => pending.idempotencyKey === requestedKey);
        if (
          entry &&
          ((entry.command.kind === "plugin" && entry.command.intentFingerprint !== null) ||
            !matchesCommand(entry, method, params))
        ) {
          throw new MutationJournalOwnershipError(
            "Runtime mutation key belongs to a different command",
          );
        }
      } else if (method === "content.stage") {
        entry = entries.find(
          (candidate) =>
            candidate.command.kind === "upload" && matchesCommand(candidate, method, params),
        );
      } else if (reviewIntent !== undefined) {
        if (method !== `history.${reviewIntent.kind}`)
          throw new MutationJournalError("Invalid history review identity");
        if (
          entries.some(
            ({ command }) =>
              command.kind === "history" &&
              command.request.method === method &&
              sameReview(command.intent, reviewIntent),
          )
        )
          throw new MutationJournalOwnershipError(
            "Resolve the original history command before submitting another review",
          );
      }
      const key = entry?.idempotencyKey ?? requestedKey;
      if (key !== undefined && claimed({ namespace: scope.namespace, idempotencyKey: key })) {
        throw new MutationJournalOwnershipError(
          "Runtime mutation identity is already owned by an active command",
        );
      }
      if (!entry) {
        if (entries.length >= MAX_ENTRIES) {
          throw new MutationJournalCapacityError("Runtime mutation journal capacity is exhausted");
        }
        entry = createEntry(
          method,
          params,
          scope,
          requestedKey ?? crypto.randomUUID(),
          reviewIntent,
        );
      }
      return mutationIdentity(entry);
    },
    authorizeDispatch(identity) {
      return dispatchEntry(identity).namespace;
    },
    markDispatched(identity) {
      const entry = dispatchEntry(identity);
      if (entry.delivery === "dispatched") return "replay";
      persistEntry({ ...entry, delivery: "dispatched" });
      return "initial";
    },
    lookup(identity) {
      validateScope(identity, requireScope());
      return { namespace: identity.namespace, delivery: readReservedEntry(identity)?.delivery };
    },
    withdrawBeforeDispatch(identity) {
      const withdrawn = readReservedEntry(identity);
      // A missing record cannot establish that the original command was unsent.
      if (withdrawn?.delivery !== "reserved") return undefined;
      removeEntry(withdrawn);
      return () => {
        if (readReservedEntry(identity)) return;
        validateIdentity(identity, requireScope());
        persistEntry(withdrawn);
      };
    },
    settle(identity) {
      const persisted = readReservedEntry(identity);
      if (!persisted) return;
      removeEntry(persisted);
    },
  };
}
