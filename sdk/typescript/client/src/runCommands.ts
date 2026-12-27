import { cloneJSON } from "@frame/sdk/json";
import {
  wireAcknowledgementCheck,
  type WireParams,
  type WireResult,
} from "@flame/runtime-client/methods";
import type { Receipt, Started, Delivery, Responded } from "@flame/runtime-client/wire";
import { readMethodResult } from "./client";
import { inspectCommand, decisionValue } from "./commandResult";
import { checkRequest, contentDigest } from "./request";
import {
  MutationLookupError,
  mutationSettlementIsUnknown,
  observedMutation,
  type MutationPromise,
} from "./mutation";
import type { WireCallPath } from "./wireCallPath";
import type { PendingRunCommand, MutationJournal } from "./mutationJournal";
import { RpcCancellationError, RpcProtocolError, OperationFailure } from "./errors";

type Operation = PendingRunCommand["operation"];
type Method = `runs.${Operation}`;

/** Matches a published opening to the local Start while its receipt is still in flight. */
export function openingKeyDigest(idempotencyKey: string): Promise<string> {
  return contentDigest(new TextEncoder().encode("start:" + idempotencyKey));
}

/** A verified command can outlive the history in which its Run was admitted. */
export interface RunAdmission {
  readonly status: "accepted" | "retired";
  readonly sessionId: string;
  readonly runId: string;
  readonly userItemId?: string;
}

export class RunHistoryRemovedError extends OperationFailure {
  override readonly name = "RunHistoryRemovedError";

  constructor(
    readonly admission: RunAdmission,
    receipt: Receipt,
  ) {
    super(
      "result_unavailable",
      "The run was accepted but its history has been removed.",
      undefined,
      receipt,
    );
  }
}

type Observation =
  | { type: "unknown"; cause: unknown }
  | { type: "notRecorded" }
  | { type: "recorded"; receipt: Receipt; admission: RunAdmission; acknowledge(): void };

export type RunCommandRecovery = {
  [K in Operation]: {
    readonly idempotencyKey: string;
    readonly operation: K;
    readonly params: WireParams<`runs.${K}`>;
    readonly observation: Observation;
    retry: MutationPromise<WireResult<`runs.${K}`>>["retry"];
  };
}[Operation];

type Lookup<M extends Method> = {
  receipt: Receipt;
  admission: RunAdmission;
  value?: WireResult<M>;
};

function mismatch(path: string): never {
  throw new RpcProtocolError("commands.get", [
    { path, detail: "does not prove the original run command" },
  ]);
}

function readAdmission(
  method: Method,
  params: WireParams<Method>,
  receipt: Receipt,
  value?: Started | Responded | Delivery,
): RunAdmission {
  const ref = (type: string) => {
    const refs = receipt.refs.filter((entry) => entry.type === type);
    if (refs.length > 1) mismatch("receipt.refs");
    return refs[0]?.id;
  };
  const sessionId = ref("Session");
  const runId = ref("Run");
  const itemId = ref("Item");
  if (!sessionId || !runId) mismatch("receipt.refs");
  if ("target" in params) {
    if (params.target.kind === "existing" && params.target.sessionId !== sessionId)
      mismatch("receipt.refs");
    if (!itemId) mismatch("receipt.refs");
    if (
      value &&
      (!("runId" in value) ||
        value.sessionId !== sessionId ||
        value.runId !== runId ||
        value.userItemId !== itemId ||
        (params.target.kind === "existing" && value.historyId !== params.target.historyId))
    )
      mismatch("decision.value");
  } else if (
    sessionId !== params.sessionId ||
    runId !== params.rootRunId ||
    Boolean(itemId) !== Boolean(params.input?.length)
  ) {
    mismatch("receipt.refs");
  }
  const identity = { sessionId, runId, userItemId: itemId };
  if (!value) return { status: "retired", ...identity };
  if ("resolutions" in value && value.rootRunId !== runId) mismatch("decision.value.rootRunId");
  const delivery = "origin" in value ? value : value.delivery;
  const expectedOrigin =
    method === "runs.start" ? "opening" : method === "runs.respond" ? "response" : "steer";
  if (
    delivery?.userItemId !== itemId ||
    (delivery && (delivery.rootRunId !== runId || delivery.origin !== expectedOrigin))
  )
    mismatch("decision.value.delivery");
  return { status: "accepted", ...identity };
}

export function createRunCommands(
  { callDirect, dispatchCommand, openMutation }: WireCallPath,
  journal: MutationJournal,
) {
  async function lookup<M extends Method>(
    method: M,
    params: WireParams<M>,
    scope: string,
    key: string,
    signal?: AbortSignal,
  ): Promise<Lookup<M> | undefined> {
    const result = await inspectCommand(callDirect, method, key, scope, signal);
    if (result.state === "absent") return;
    const { receipt, decision } = result;
    if (!receipt) mismatch("receipt");
    if (result.body?.state === "expired" && result.outcome === "done") {
      return { receipt, admission: readAdmission(method, params, receipt) };
    }
    if (!decision) throw MutationLookupError.observed(result);
    const value = readMethodResult(
      method,
      decisionValue(decision),
      wireAcknowledgementCheck(method, params),
      "value",
      receipt.requestId,
    ) as WireResult<M> & (Started | Responded | Delivery);
    return { receipt, admission: readAdmission(method, params, receipt, value), value };
  }

  function accepted<M extends Method>(record: Lookup<M>): WireResult<M> {
    if (!record.value) throw new RunHistoryRemovedError(record.admission, record.receipt);
    return record.value;
  }

  function execute<M extends Method>(
    method: M,
    params: WireParams<M>,
    signal?: AbortSignal,
    original?: PendingRunCommand,
  ): MutationPromise<WireResult<M>> {
    return openMutation(
      method,
      params,
      async (prepared, reservation, attemptSignal) => {
        const { namespace, delivery } = reservation.lookup();
        const key = reservation.idempotencyKey;
        if (delivery !== "reserved") {
          const record = await lookup(method, prepared, namespace, key, attemptSignal);
          if (record) return accepted(record);
        }
        try {
          return await dispatchCommand(method, prepared, reservation, { signal: attemptSignal });
        } catch (error) {
          const timeout =
            attemptSignal?.aborted &&
            attemptSignal.reason instanceof DOMException &&
            attemptSignal.reason.name === "TimeoutError";
          if (!timeout && (attemptSignal?.aborted || !mutationSettlementIsUnknown(error)))
            throw error;
          const record = await lookup(
            method,
            prepared,
            namespace,
            key,
            timeout ? undefined : attemptSignal,
          );
          if (!record) throw error;
          return accepted(record);
        }
      },
      { signal, original },
    );
  }

  async function recoverCommand(
    command: PendingRunCommand,
    signal?: AbortSignal,
  ): Promise<RunCommandRecovery> {
    const method: Method = `runs.${command.operation}`;
    const { idempotencyKey, namespace } = command;
    const params = checkRequest(method, cloneJSON(command.params));
    let observation: Observation;
    let record: Lookup<Method> | undefined;
    try {
      record = await lookup(method, params, namespace, idempotencyKey, signal);
      observation = record
        ? {
            type: "recorded",
            receipt: record.receipt,
            admission: record.admission,
            acknowledge: command.acknowledge,
          }
        : { type: "notRecorded" };
    } catch (cause) {
      if (cause instanceof RpcCancellationError) throw cause;
      observation = { type: "unknown", cause };
    }
    return {
      idempotencyKey,
      operation: command.operation,
      params,
      observation,
      retry: (options?: { signal?: AbortSignal }) =>
        record
          ? observedMutation(idempotencyKey, () => accepted(record))
          : execute(method, command.params, options?.signal, command),
    } as RunCommandRecovery;
  }

  return {
    execute,
    pendingStarts: () =>
      journal.pendingCommands().flatMap((command) => {
        if (command.operation !== "start" || command.params.target.kind !== "new") return [];
        return [
          {
            idempotencyKey: command.idempotencyKey,
            workspaceId: command.params.target.opening?.workspaceId,
            input: structuredClone(command.params.input),
            retry: (signal?: AbortSignal) => execute("runs.start", command.params, signal, command),
          },
        ];
      }),
    recover: async (signal?: AbortSignal, sessionId?: string) =>
      Promise.all(
        journal
          .pendingCommands()
          .filter((command) => {
            if (sessionId === undefined) return true;
            if (command.operation === "start")
              return (
                command.params.target.kind === "existing" &&
                command.params.target.sessionId === sessionId
              );
            return command.params.sessionId === sessionId;
          })
          .map((command) => recoverCommand(command, signal)),
      ),
  };
}
