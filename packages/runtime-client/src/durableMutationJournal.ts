import type { CallPluginRequest, RequestMeta } from "@flame/runtime-client/wire";
import type { WireMethodName } from "@flame/runtime-client/methods";
import { checkRequest, pluginMethod } from "./request";
import { canonicalJSON, cloneJSON } from "@frame/sdk/json";
import { isIdempotencyKey } from "./idempotencyKey";
import {
  type CapturedPluginCommand,
  type DurableMutationIdentity,
  type JournalEntry,
  MAX_IDENTITY_LENGTH,
  type MutationKey,
  type PendingRuntimeCommand,
  type PluginCommandInput,
  captureJournalCommand,
  decodeJournalEntry,
  fingerprintCommand,
  isSteerCommand,
  matchesCommand,
  mutationIdentity,
  pluginRouteForIntent,
  runtimeCommandMethod,
  validSteerItem,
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

const ENTRY_PREFIX = "entry:";

const MILLISECONDS_PER_SECOND = 1_000;

// Serialized stores must preserve exact JSON values with parseJSON/stringifyJSON.
export interface MutationJournalStorage {
  get(key: string): unknown;
  set(key: string, value: unknown): void;
  remove(key: string): void;
  keys(): string[];
}

export interface MutationJournalScope {
  namespace: string;
  retentionSeconds: number;
}

export type DispatchPhase = "initial" | "replay";

type IsClaimed = (key: MutationKey) => boolean;

export interface DurableMutationJournal {
  requireScope(): MutationJournalScope;
  matchesPluginCommandIntent(identity: DurableMutationIdentity, intent: string): boolean;
  findPluginCommand(
    namespace: string,
    intent: string,
    input: PluginCommandInput,
    claimed: IsClaimed,
  ): CapturedPluginCommand | undefined;
  stagePluginCommand(
    namespace: string,
    intent: string,
    request: CallPluginRequest,
    claimed: IsClaimed,
    requestMeta: RequestMeta | null,
  ): CapturedPluginCommand;
  pendingEntries(): JournalEntry[];
  replayableEntries(): JournalEntry[];
  validatePluginCommand(identity: DurableMutationIdentity, request: CallPluginRequest): void;
  recoverRuntimeCommand(command: PendingRuntimeCommand, params: unknown): DurableMutationIdentity;
  reserve(
    method: WireMethodName,
    params: unknown,
    requestedKey: string | undefined,
    claimed: IsClaimed,
    requestMeta: RequestMeta | null,
  ): DurableMutationIdentity;
  authorizeDispatch(identity: DurableMutationIdentity): string;
  markDispatched(identity: DurableMutationIdentity): DispatchPhase;
  lookupNamespace(identity: DurableMutationIdentity): string;
  steerItemId(identity: DurableMutationIdentity): string | null;
  bindSteerItem(identity: DurableMutationIdentity, userItemId: string): string;
  withdrawBeforeDispatch(identity: DurableMutationIdentity): (() => void) | undefined;
  settle(identity: DurableMutationIdentity): void;
}

export interface DurableMutationJournalOptions {
  storage: MutationJournalStorage;
  scope: () => MutationJournalScope | null | undefined;
  now: () => number;
  admitNewCommand(method: WireMethodName, params: unknown, requestMeta: RequestMeta | null): void;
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
    Number.isInteger(scope.retentionSeconds) &&
    scope.retentionSeconds > 0
  );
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
  intent: string,
  input: PluginCommandInput,
  claimed: IsClaimed,
): CapturedPluginCommand | undefined {
  const matches = entries.flatMap((entry) => {
    const route = pluginRouteForIntent(entry, intent);
    return route === undefined ? [] : [{ entry, route }];
  });
  if (matches.length > 1)
    throw new MutationJournalOwnershipError(
      "plugin command intent names multiple unresolved commands",
    );
  const match = matches[0];
  if (!match) return undefined;
  const { entry, route } = match;
  const candidate = checkRequest("plugins.call", {
    route: { ...route, contract: input.contract, method: input.method },
    input: input.input,
  });
  if (!matchesCommand(entry, pluginMethod(candidate.route).delivery, candidate, entry.requestMeta))
    throw new MutationJournalOwnershipError(
      "plugin command intent requires its original contract and input",
    );
  if (claimed(entry))
    throw new MutationJournalOwnershipError(
      "plugin command intent is already owned by an active command",
    );
  return { identity: mutationIdentity(entry), request: { route, input: candidate.input } };
}

export function openDurableMutationJournal(
  options: DurableMutationJournalOptions,
): DurableMutationJournal {
  const persistEntry = (entry: JournalEntry) =>
    persistValue(options.storage, mutationEntryKey(entry), entry);

  const reserveEntry = (identity: DurableMutationIdentity): JournalEntry => {
    const entry: JournalEntry = { ...identity, delivery: "reserved", steerItemId: null };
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
    Math.min(
      identity.expiresAt,
      identity.createdAt + scope.retentionSeconds * MILLISECONDS_PER_SECOND,
    ) <= options.now();

  const validateIdentity = (identity: DurableMutationIdentity, scope: MutationJournalScope) => {
    if (identity.namespace !== scope.namespace) {
      throw new MutationJournalOwnershipError(
        "Runtime mutation identity belongs to a replaced Runtime store",
      );
    }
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
    method: WireMethodName,
    params: unknown,
    scope: MutationJournalScope,
    idempotencyKey: string,
    requestMeta: RequestMeta | null,
    intent: string | null = null,
  ) => {
    const createdAt = options.now();
    const salt = crypto.randomUUID();
    const command = captureJournalCommand(method, params, salt, intent);
    options.admitNewCommand(method, params, requestMeta);
    return reserveEntry({
      salt,
      namespace: scope.namespace,
      fingerprint: fingerprintCommand(salt, method, params, requestMeta),
      idempotencyKey,
      createdAt,
      expiresAt: createdAt + scope.retentionSeconds * MILLISECONDS_PER_SECOND,
      command,
      requestMeta,
    });
  };

  return {
    requireScope,
    matchesPluginCommandIntent(identity, intent) {
      if (!validText(intent, MAX_IDENTITY_LENGTH))
        throw new MutationJournalError("plugin command intent is invalid");
      const entry = readReservedEntry(identity);
      return entry !== undefined && pluginRouteForIntent(entry, intent) !== undefined;
    },
    findPluginCommand(namespace, intent, input, claimed) {
      if (!validText(intent, MAX_IDENTITY_LENGTH))
        throw new MutationJournalError("plugin command intent is invalid");
      return selectPluginCommand(loadEntries(options.storage, namespace), intent, input, claimed);
    },
    stagePluginCommand(namespace, intent, request, claimed, requestMeta) {
      const scope = requireScope();
      if (scope.namespace !== namespace)
        throw new MutationJournalOwnershipError(
          "plugin command was prepared for a replaced Runtime store",
        );
      request = checkRequest("plugins.call", cloneJSON(request));
      const entries = loadEntries(options.storage, namespace);
      const original = selectPluginCommand(
        entries,
        intent,
        { contract: request.route.contract, method: request.route.method, input: request.input },
        claimed,
      );
      if (original) return original;
      const method = pluginMethod(request.route).delivery;
      if (entries.length >= MAX_ENTRIES)
        throw new MutationJournalCapacityError("Runtime mutation journal capacity is exhausted");
      const entry = createEntry(method, request, scope, crypto.randomUUID(), requestMeta, intent);
      return { identity: mutationIdentity(entry), request };
    },
    pendingEntries() {
      const scope = availableScope();
      return scope ? loadEntries(options.storage, scope.namespace) : [];
    },
    replayableEntries() {
      const scope = availableScope();
      if (!scope) return [];
      return loadEntries(options.storage, scope.namespace).filter(
        (entry) => !expired(entry, scope),
      );
    },
    validatePluginCommand(identity, request) {
      validateIdentity(identity, requireScope());
      readReservedEntry(identity);
      if (
        !matchesCommand(
          identity,
          pluginMethod(request.route).delivery,
          request,
          identity.requestMeta,
        )
      ) {
        throw new MutationJournalOwnershipError(
          "original plugin command differs from retained identity",
        );
      }
    },
    recoverRuntimeCommand(command, params) {
      if (!isIdempotencyKey(command.idempotencyKey)) {
        throw new MutationJournalError("Runtime mutation key is invalid");
      }
      const entry = readEntry(options.storage, mutationEntryKey(command));
      if (
        !entry ||
        runtimeCommandMethod(entry.command) !== command.method ||
        !matchesCommand(entry, command.method, params, entry.requestMeta)
      ) {
        throw new MutationJournalOwnershipError(
          "Runtime command does not match a retained journal entry",
        );
      }
      return mutationIdentity(entry);
    },
    reserve(method, params, requestedKey, claimed, requestMeta) {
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
            !matchesCommand(entry, method, params, requestMeta))
        ) {
          throw new MutationJournalOwnershipError(
            "Runtime mutation key belongs to a different command",
          );
        }
      } else if (method === "sessions.import") {
        // Reselecting the archive supplies the original bytes after a client reload.
        entry = entries.find((pending) =>
          matchesCommand(pending, method, params, pending.requestMeta),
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
          requestMeta,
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
    lookupNamespace(identity) {
      readReservedEntry(identity);
      return identity.namespace;
    },
    steerItemId(identity) {
      return readReservedEntry(identity)?.steerItemId ?? null;
    },
    bindSteerItem(identity, userItemId) {
      if (!isSteerCommand(identity.command) || !validSteerItem(userItemId))
        throw new MutationJournalOwnershipError(
          "Runtime input identity does not belong to a Steer command",
        );
      const persisted = readReservedEntry(identity);
      if (!persisted)
        throw new MutationJournalOwnershipError("Runtime input identity has no reserved command");
      if (persisted.steerItemId !== null && persisted.steerItemId !== userItemId)
        throw new MutationJournalOwnershipError(
          "Runtime changed the original Steer input identity",
        );
      if (persisted.steerItemId === null) persistEntry({ ...persisted, steerItemId: userItemId });
      return userItemId;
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
