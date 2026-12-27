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
import { mutationSettlementIsUnknown, observedMutation, type MutationPromise } from "./mutation";
import type { WireCallPath } from "./wireCallPath";
import type { PendingRunCommand, MutationJournal } from "./mutationJournal";
import { RpcCancellationError } from "./errors";
import {
  readRunAdmission,
  checkRunDelivery,
  RunHistoryRemovedError,
  type RunAdmission,
} from "./runAdmission";

type Operation = PendingRunCommand["operation"];
type Method = `runs.${Operation}`;

/** Matches a published opening to the local Start while its receipt is still in flight. */
export function openingKeyDigest(idempotencyKey: string): Promise<string> {
  return contentDigest(new TextEncoder().encode("start:" + idempotencyKey));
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
    const { receipt, admission } = readRunAdmission(params, result);
    if (!result.decision) return { receipt, admission };
    const value = readMethodResult(
      method,
      decisionValue(result.decision),
      wireAcknowledgementCheck(method, params),
      "value",
      receipt.requestId,
    ) as WireResult<M> & (Started | Responded | Delivery);
    checkRunDelivery(method, params, admission, value);
    return { receipt, admission, value };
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
