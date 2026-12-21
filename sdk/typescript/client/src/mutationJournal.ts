import {
  mutationEntryKey,
  openDurableMutationJournal,
  type DurableMutationJournal,
  type DurableMutationJournalOptions,
  type DispatchPhase,
} from "./durableMutationJournal";
import {
  mutationIdentity,
  runtimeCommandMethod,
  type DurableMutationIdentity,
  type MutationKey,
  type ReviewIntent,
  type JournalMethod,
  type PendingRuntimeCommand,
  type RunCommand,
  type WorktreeCommand,
  type PluginCommandInput,
  type PluginCommandBinding,
} from "./mutationJournalEntry";
import {
  MutationJournalCleanupError,
  MutationJournalError,
  MutationJournalOwnershipError,
  type MutationConfirmation,
} from "./mutationJournalErrors";
import {
  MutationLookupError,
  mutationHandle,
  mutationSettlementIsUnknown,
  type MutationPromise,
} from "./mutation";
import type { CallPluginRequest, InvocationTarget } from "@flame/runtime-client/wire";
import {
  isErrorType,
  OperationFailure,
  RpcCancellationError,
  RpcError,
  RpcTransportError,
} from "./errors";
import type { PluginDeliveryMethod } from "./request";
import { canonicalJSON, cloneJSON } from "@frame/sdk/json";

export type { PluginCommandInput, PluginCommandBinding } from "./mutationJournalEntry";

export {
  MutationJournalCapacityError,
  MutationJournalOwnershipError,
  MutationJournalScopeUnavailableError,
  MutationJournalStorageError,
} from "./mutationJournalErrors";
export type { MutationJournalScope, MutationJournalStorage } from "./durableMutationJournal";

export interface MutationReservation {
  readonly idempotencyKey: string;
  lookup(): ReturnType<DurableMutationJournal["lookup"]>;
  authorizeDispatch(): string;
  markDispatched(): DispatchPhase;
  track<T>(create: () => MutationPromise<T>): MutationPromise<T>;
}

interface PendingWorktreeCommand {
  readonly request: WorktreeCommand;
  readonly idempotencyKey: string;
  readonly namespace: string;
}

export interface PluginCommandIdentity {
  readonly idempotencyKey: string;
  readonly binding: InvocationTarget;
  readonly method: PluginDeliveryMethod;
  matchesIntent(intent: string): boolean;
}

export interface PluginCommandReservation extends PluginCommandIdentity {
  readonly state: "recoverable";
  readonly namespace: string;
  reserve(action: PluginRecoveryAction): MutationReservation;
}

export type ActivePluginCommand = PluginCommandIdentity & { readonly state: "active" };
type PluginCommandEntry = ActivePluginCommand | PluginCommandReservation;

type PluginRecoveryAction = "recover" | "retire";
type PluginCommandResolution =
  | { readonly type: "confirmed" }
  | { readonly type: "retired" }
  | { readonly type: "refused"; readonly code?: string };

export type PluginRecoveryResolution<T> =
  | { readonly type: "confirmed"; readonly output: T }
  | Exclude<PluginCommandResolution, { type: "confirmed" }>;

type PluginCommandChangeWith<Resolution> = { readonly idempotencyKey: string } & (
  { readonly type: "availability" } | { readonly type: "resolved"; readonly resolution: Resolution }
);

export type PluginCommandChange = PluginCommandChangeWith<PluginCommandResolution>;

type JournalPluginCommandChange = PluginCommandChangeWith<PluginRecoveryResolution<unknown>> & {
  readonly binding: InvocationTarget;
};

function recoveryResolution(
  action: PluginRecoveryAction,
  confirmation: MutationConfirmation<unknown>,
): PluginRecoveryResolution<unknown> {
  if (confirmation.type === "accepted")
    return action === "retire"
      ? { type: "retired" }
      : { type: "confirmed", output: confirmation.result };
  if (isErrorType(confirmation.error, "command_retired")) return { type: "retired" };
  return confirmation.error instanceof OperationFailure
    ? { type: "refused", code: confirmation.error.code }
    : { type: "refused" };
}

export type PendingRunCommand = RunCommand & {
  readonly idempotencyKey: string;
  readonly namespace: string;
  acknowledge(): void;
  reserve(): MutationReservation;
};

type UnconfirmedAttempt =
  { type: "unrecordedRefusal"; error: RpcError | RpcTransportError } | { type: "unresolved" };

type AttemptOutcome<T> =
  | UnconfirmedAttempt
  | { type: "confirmed"; confirmation: MutationConfirmation<T> }
  | { type: "canceled" };

type MutationObservation<T> =
  | UnconfirmedAttempt
  | { type: "unobserved" }
  | { type: "confirmed"; mutation: ConfirmedMutation<T> };

export type MutationJournalCleanupObserver = (failure: MutationJournalCleanupError) => void;

class ConfirmedMutation<T> {
  #cleanup: (() => void) | undefined;
  #publishResolution?: () => void;

  constructor(
    private readonly confirmation: MutationConfirmation<T>,
    cleanup: () => void,
    publishResolution?: () => void,
  ) {
    this.#cleanup = cleanup;
    this.#publishResolution = publishResolution;
  }

  tryCleanup(): MutationJournalCleanupError<T> | undefined {
    if (!this.#cleanup) return;
    try {
      this.#cleanup();
    } catch (cause) {
      return new MutationJournalCleanupError(
        this.confirmation,
        () => {
          const failure = this.tryCleanup();
          if (failure) throw failure;
        },
        cause,
      );
    }
    this.#cleanup = undefined;
  }

  publishResolution(): boolean {
    const publish = this.#publishResolution;
    if (!publish) return false;
    this.#publishResolution = undefined;
    publish();
    return true;
  }

  result(): T {
    if (this.confirmation.type === "refused") throw this.confirmation.error;
    return this.confirmation.result;
  }
}

// Caller-owned copies of admitted journal data must retain exact JSON numbers.
function copyJournalProjection<T>(value: T): T {
  const copy: unknown = cloneJSON(value);
  return copy as T;
}

const PLUGIN_COMMANDS_CHANGED = "plugin-commands-changed";

export class MutationJournal {
  readonly #journal: DurableMutationJournal;
  readonly #claims = new Map<string, DurableMutationIdentity>();
  readonly #preparing = new Set<string>();
  readonly #lifetime = new AbortController();
  readonly #pluginCommandChanges = new EventTarget();
  #pluginCommandVersion = 0;

  constructor(
    journal: DurableMutationJournal,
    private readonly onCleanupFailure: MutationJournalCleanupObserver = (failure) =>
      console.error(failure),
  ) {
    this.#journal = journal;
  }

  pendingRuntimeCommands(): PendingRuntimeCommand[] {
    this.#assertCurrent();
    return this.#journal.pendingEntries().flatMap((entry) => {
      const { command, namespace, idempotencyKey } = entry;
      const method = runtimeCommandMethod(command);
      if (!method || this.#claimed(entry)) return [];
      return [{ method, idempotencyKey, namespace }];
    });
  }

  readonly #pendingChanges = new EventTarget();
  subscribePending(notify: () => void) {
    const stop = this.#journal.subscribe(notify);
    this.#pendingChanges.addEventListener("change", notify);
    return () => {
      stop();
      this.#pendingChanges.removeEventListener("change", notify);
    };
  }

  #acknowledge(identity: DurableMutationIdentity) {
    // A local editor checkpoint may finish after its original connection retires.
    // settle verifies that the exact entry still belongs to the captured namespace.
    this.#journal.settle(identity);
    this.#pendingChanges.dispatchEvent(new Event("change"));
  }

  pendingUploads() {
    this.#assertCurrent();
    return this.#journal.pendingEntries().flatMap((entry) => {
      if (entry.command.kind !== "upload" || this.#claimed(entry)) return [];
      const { namespace, idempotencyKey } = entry;
      return [{ namespace, idempotencyKey }];
    });
  }

  pendingReviews() {
    this.#assertCurrent();
    return this.#journal.pendingEntries().flatMap((entry) => {
      const { command, namespace, idempotencyKey } = entry;
      if (command.kind !== "history" || this.#claimed(entry)) return [];
      const identity = mutationIdentity(entry);
      return [
        {
          request: copyJournalProjection(command.request),
          intent: copyJournalProjection(command.intent),
          namespace,
          idempotencyKey,
          acknowledge: () => this.#acknowledge(identity),
        },
      ];
    });
  }

  pendingWorktreeCommands(): PendingWorktreeCommand[] {
    this.#assertCurrent();
    return this.#journal
      .pendingEntries()
      .sort((left, right) => left.createdAt - right.createdAt)
      .flatMap((entry) => {
        const { command, namespace, idempotencyKey } = entry;
        if (command.kind !== "worktree" || this.#claimed(entry)) return [];
        return [{ request: command.request, idempotencyKey, namespace }];
      });
  }

  recoverRuntimeCommand(command: PendingRuntimeCommand, params: unknown): MutationReservation {
    this.#assertCurrent();
    if (this.#claimed(command)) {
      throw new MutationJournalOwnershipError(
        "Runtime mutation identity is already owned by an active command",
      );
    }
    return this.#claim(this.#journal.recoverRuntimeCommand(command, params));
  }

  pluginCommands(): PluginCommandEntry[] {
    this.#assertCurrent();
    return this.#journal.pendingEntries().flatMap<PluginCommandEntry>((entry) => {
      const { command } = entry;
      if (command.kind !== "plugin") return [];
      const identity = mutationIdentity(entry);
      const reference: PluginCommandIdentity = {
        idempotencyKey: identity.idempotencyKey,
        binding: copyJournalProjection(command.binding),
        method: command.method,
        matchesIntent: (intent) => {
          this.#assertCurrent();
          return this.#journal.matchesPluginCommandIntent(identity, intent);
        },
      };
      if (this.#claimed(identity)) return [{ ...reference, state: "active" }];
      return [
        {
          ...reference,
          state: "recoverable",
          namespace: identity.namespace,
          reserve: (action) => {
            this.#assertCurrent();
            if (this.#claimed(identity))
              throw new MutationJournalOwnershipError(
                "plugin command is already owned by an active attempt",
              );
            return this.#claim(identity, action);
          },
        },
      ];
    });
  }

  pluginCommandsVersion = (): number => this.#pluginCommandVersion;

  subscribePluginCommands = (listener: (change: PluginCommandChange) => void): (() => void) =>
    this.#subscribePluginCommands((change) => {
      const { idempotencyKey, type } = change;
      if (type === "availability") listener({ idempotencyKey, type });
      else {
        const { resolution } = change;
        listener({
          idempotencyKey,
          type,
          resolution: resolution.type === "confirmed" ? { type: "confirmed" } : resolution,
        });
      }
    }, this.#lifetime.signal);

  observePluginRecovery = (
    idempotencyKey: string,
    binding: InvocationTarget,
    listener: (resolution: PluginRecoveryResolution<unknown>) => void,
    signal: AbortSignal,
  ): (() => void) => {
    const captured = copyJournalProjection(binding);
    const stop = this.#subscribePluginCommands(
      (change) => {
        if (
          change.type !== "resolved" ||
          change.idempotencyKey !== idempotencyKey ||
          canonicalJSON(change.binding) !== canonicalJSON(captured)
        )
          return;
        stop();
        // The bound observer can use the receipt without sharing mutable data with the recovery caller.
        listener(copyJournalProjection(change.resolution));
      },
      AbortSignal.any([signal, this.#lifetime.signal]),
    );
    return stop;
  };

  #subscribePluginCommands(
    listener: (change: JournalPluginCommandChange) => void,
    signal: AbortSignal,
  ): () => void {
    const changes = this.#pluginCommandChanges;
    const notify = (event: Event) =>
      listener((event as CustomEvent<JournalPluginCommandChange>).detail);
    changes.addEventListener(PLUGIN_COMMANDS_CHANGED, notify, { signal });
    return () => changes.removeEventListener(PLUGIN_COMMANDS_CHANGED, notify);
  }

  async capturePluginCommand(
    method: PluginDeliveryMethod,
    intent: string,
    input: PluginCommandInput,
    prepare: () => Promise<PluginCommandBinding>,
    signal?: AbortSignal,
  ): Promise<{ request: CallPluginRequest; reservation: MutationReservation }> {
    this.#assertCurrent();
    if (signal?.aborted) throw new RpcCancellationError(signal.reason);
    const { namespace } = this.#journal.requireScope();
    const preparation = JSON.stringify([namespace, intent]);
    if (this.#preparing.has(preparation))
      throw new MutationJournalOwnershipError("plugin command intent is already being prepared");
    this.#preparing.add(preparation);
    try {
      const preparedInput = copyJournalProjection(input);
      let captured = this.#journal.findPluginCommand(
        namespace,
        method,
        intent,
        preparedInput,
        this.#claimed,
      );
      if (!captured) {
        const binding = await prepare();
        this.#assertCurrent();
        if (signal?.aborted) throw new RpcCancellationError(signal.reason);
        captured = this.#journal.stagePluginCommand(
          namespace,
          method,
          intent,
          { ...binding, ...preparedInput },
          this.#claimed,
        );
      }
      return { request: captured.request, reservation: this.#claim(captured.identity) };
    } finally {
      this.#preparing.delete(preparation);
    }
  }
  pendingCommands(): PendingRunCommand[] {
    this.#assertCurrent();
    return this.#journal.pendingEntries().flatMap((entry) => {
      const { command } = entry;
      if (command.kind !== "run" || this.#claimed(entry)) return [];
      const identity = mutationIdentity(entry);
      const pending: PendingRunCommand = {
        ...copyJournalProjection(command.request),
        idempotencyKey: identity.idempotencyKey,
        namespace: identity.namespace,
        acknowledge: () => this.#acknowledge(identity),
        reserve: () => {
          this.#assertCurrent();
          if (this.#claimed(identity))
            throw new MutationJournalOwnershipError(
              "Runtime mutation identity is already owned by an active command",
            );
          return this.#claim(identity);
        },
      };
      return [pending];
    });
  }

  reserve(
    method: JournalMethod,
    params: unknown,
    requestedKey?: string,
    reviewIntent?: ReviewIntent,
  ): MutationReservation {
    this.#assertCurrent();
    const identity = this.#journal.reserve(
      method,
      params,
      requestedKey,
      this.#claimed,
      reviewIntent,
    );
    return this.#claim(identity);
  }

  #claim(identity: DurableMutationIdentity, recovery?: PluginRecoveryAction): MutationReservation {
    this.#own(identity);
    return {
      idempotencyKey: identity.idempotencyKey,
      lookup: () => {
        this.#assertClaim(identity);
        return this.#journal.lookup(identity);
      },
      authorizeDispatch: () => {
        this.#assertClaim(identity);
        return this.#journal.authorizeDispatch(identity);
      },
      markDispatched: () => {
        this.#assertClaim(identity);
        return this.#journal.markDispatched(identity);
      },
      track: (create) => this.#track(identity, create, recovery),
    };
  }

  dispose(): void {
    if (this.#lifetime.signal.aborted) return;
    this.#lifetime.abort();
    this.#claims.clear();
  }

  #own(identity: DurableMutationIdentity): void {
    this.#claims.set(mutationEntryKey(identity), identity);
    this.#publishCommandChange(identity);
  }

  #claimed = (key: MutationKey): boolean => this.#claims.has(mutationEntryKey(key));

  #publishCommandChange(
    identity: DurableMutationIdentity,
    resolution?: PluginRecoveryResolution<unknown>,
  ): void {
    this.#pendingChanges.dispatchEvent(new Event("change"));
    if (identity.command.kind !== "plugin") return;
    this.#pluginCommandVersion += 1;
    const {
      idempotencyKey,
      command: { binding },
    } = identity;
    const change: JournalPluginCommandChange = resolution
      ? { type: "resolved", idempotencyKey, binding, resolution }
      : { type: "availability", idempotencyKey, binding };
    this.#pluginCommandChanges.dispatchEvent(
      new CustomEvent(PLUGIN_COMMANDS_CHANGED, { detail: change }),
    );
  }

  #track<T>(
    identity: DurableMutationIdentity,
    create: () => MutationPromise<T>,
    recovery?: PluginRecoveryAction,
  ): MutationPromise<T> {
    const idempotencyKey = identity.idempotencyKey;
    const claimKey = mutationEntryKey(identity);
    let activeAttempts = 0;
    let observation: MutationObservation<T> = { type: "unobserved" };
    let reopen: (() => void) | undefined;
    const releaseClaim = () => {
      if (this.#claims.get(claimKey) !== identity) return;
      this.#claims.delete(claimKey);
      if (observation.type !== "confirmed" || !observation.mutation.publishResolution()) {
        this.#publishCommandChange(identity);
      }
    };
    const confirmationOf = (confirmation: MutationConfirmation<T>): MutationObservation<T> => {
      const resolution = recovery && recoveryResolution(recovery, confirmation);
      return {
        type: "confirmed",
        mutation: new ConfirmedMutation(
          confirmation,
          () => {
            const { command } = identity;
            const handoff =
              command.kind === "history" &&
              command.intent.kind === "rollback" &&
              command.intent.handoff;
            if (!handoff || confirmation.type !== "accepted") this.#journal.settle(identity);
            releaseClaim();
          },
          resolution && (() => this.#publishCommandChange(identity, resolution)),
        ),
      };
    };
    const finish = (outcome: AttemptOutcome<T>) => {
      if (observation.type !== "confirmed") {
        switch (outcome.type) {
          case "confirmed":
            observation = confirmationOf(outcome.confirmation);
            break;
          case "unrecordedRefusal":
            if (observation.type !== "unresolved") observation = outcome;
            break;
          case "canceled":
          case "unresolved":
            observation = { type: "unresolved" };
            break;
        }
      }
      activeAttempts--;
      if (activeAttempts !== 0) return;
      // A refusal of one delivery cannot establish the result of another.
      if (observation.type === "unrecordedRefusal") {
        observation = confirmationOf({ type: "refused", error: observation.error });
      }
      if (observation.type === "confirmed") {
        this.#cleanConfirmed(observation.mutation);
        observation.mutation.publishResolution();
        return;
      }
      try {
        // A preflight failure is as definitive as cancellation while the
        // durable owner still proves that no attempt crossed dispatch.
        reopen = this.#journal.withdrawBeforeDispatch(identity);
        if (reopen) observation = { type: "unobserved" };
      } finally {
        releaseClaim();
      }
    };
    const observe = (start: () => MutationPromise<T>): MutationPromise<T> => {
      this.#assertClaim(identity);
      activeAttempts += 1;
      let mutation: MutationPromise<T>;
      try {
        mutation = start();
      } catch (cause) {
        finish({ type: "unresolved" });
        throw new MutationLookupError(cause);
      }
      const tracked = mutation.then(
        (value) => {
          finish({ type: "confirmed", confirmation: { type: "accepted", result: value } });
          return value;
        },
        (error: unknown) => {
          if (error instanceof RpcCancellationError) {
            finish({ type: "canceled" });
          } else if (mutationSettlementIsUnknown(error) || error instanceof MutationJournalError) {
            finish({ type: "unresolved" });
          } else if (
            (error instanceof RpcError && error.data.recorded === false) ||
            error instanceof RpcTransportError
          ) {
            finish({ type: "unrecordedRefusal", error });
          } else {
            finish({ type: "confirmed", confirmation: { type: "refused", error } });
          }
          throw error;
        },
      );
      const retry: MutationPromise<T>["retry"] = (options) => {
        if (observation.type === "confirmed") {
          const confirmed = observation.mutation;
          const result = Promise.resolve().then(() => {
            // The last active attempt retires the entry that the other attempts still use.
            if (activeAttempts === 0) this.#cleanConfirmed(confirmed);
            return confirmed.result();
          });
          return mutationHandle(result, idempotencyKey, retry);
        }
        try {
          this.#assertCurrent();
          const claimed = this.#claims.get(claimKey);
          if (claimed && claimed !== identity)
            throw new MutationJournalOwnershipError(
              "Runtime mutation identity is already owned by another attempt",
            );
          if (!claimed) {
            reopen?.();
            reopen = undefined;
            this.#own(identity);
          }
          return observe(() => mutation.retry(options));
        } catch (error) {
          return mutationHandle(Promise.reject(error), idempotencyKey, retry);
        }
      };
      return mutationHandle(tracked, idempotencyKey, retry);
    };
    return observe(create);
  }

  #cleanConfirmed<T>(confirmed: ConfirmedMutation<T>): void {
    const failure = confirmed.tryCleanup();
    if (!failure) return;
    try {
      this.onCleanupFailure(failure);
    } catch (observerFailure) {
      console.error(
        new AggregateError([failure, observerFailure], "mutation journal cleanup observer failed"),
      );
    }
  }

  #assertClaim(identity: DurableMutationIdentity): void {
    this.#assertCurrent();
    if (this.#claims.get(mutationEntryKey(identity)) !== identity) {
      throw new MutationJournalOwnershipError(
        "Runtime mutation identity is no longer owned by this client",
      );
    }
  }

  #assertCurrent(): void {
    if (this.#lifetime.signal.aborted) {
      throw new MutationJournalOwnershipError("Runtime mutation client was closed");
    }
  }
}

export function createMutationJournal({
  onCleanupFailure,
  ...options
}: Omit<DurableMutationJournalOptions, "storage" | "now"> &
  Partial<Pick<DurableMutationJournalOptions, "storage" | "now">> & {
    onCleanupFailure?: MutationJournalCleanupObserver;
  }): MutationJournal {
  const values = new Map<string, unknown>();
  const storage = options.storage ?? {
    get: (key: string) => values.get(key),
    set: (key: string, value: unknown) => void values.set(key, value),
    remove: (key: string) => void values.delete(key),
    keys: () => [...values.keys()],
  };
  return new MutationJournal(
    openDurableMutationJournal({ ...options, storage, now: options.now ?? Date.now }),
    onCleanupFailure,
  );
}
