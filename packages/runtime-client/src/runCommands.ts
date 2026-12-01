import { cloneJSON } from "@frame/sdk/json";
import { wireAcknowledgementCheck, type WireParams } from "@flame/runtime-client/methods";
import { checkRequest } from "./request";
import type { RpcCallOptions } from "./client";
import {
  MutationLookupError,
  mutationSettlementIsUnknown,
  observedMutation,
  type MutationPromise,
} from "./mutation";
import type { WireCallPath, WireCallPathOptions } from "./wireCallPath";
import type {
  ResumeRunRequest,
  ResumeRunResponse,
  StartRunResponse,
  SteerRunResponse,
  SteerRunRequest,
  RunEvent,
  RunAcceptance,
  GetRunAcceptanceRequest,
  StartRunRequest,
} from "@flame/runtime-client/wire";
import {
  callOrDispose,
  streamRunEvents,
  type RunStreamTarget,
  type StreamingResult,
} from "./stream";
import type { PendingRunCommand } from "./mutationJournal";
import { RpcCancellationError, RpcProtocolError } from "./errors";

import type { MutationJournal, MutationReservation } from "./mutationJournal";

export interface RunOpeningResult<R> {
  result: R;
  observation:
    | { type: "stream"; events: AsyncIterable<RunEvent> }
    | { type: "snapshot"; sessionId: string }
    | { type: "retired"; sessionId: string };
}

export type SteerCommandResult = SteerRunResponse & { type: "accepted" | "retired" };

type RecordedAcceptance = Exclude<RunAcceptance, { type: "notRecorded" }>;
type RecordedInputAcceptance = RecordedAcceptance & { userItemId: string };

interface CommandObservation {
  readonly idempotencyKey: string;
  readonly observation:
    | { type: "unknown"; cause: unknown }
    | Extract<RunAcceptance, { type: "notRecorded" }>
    | {
        type: "recorded";
        acceptance: RecordedAcceptance;
        acknowledge(): void;
      };
}

export type RunCommandRecovery = CommandObservation &
  (
    | ({ operation: "start"; params: StartRunRequest } & Pick<
        MutationPromise<RunOpeningResult<StartRunResponse>>,
        "retry"
      >)
    | ({ operation: "resume"; params: ResumeRunRequest } & Pick<
        MutationPromise<RunOpeningResult<ResumeRunResponse>>,
        "retry"
      >)
    | ({ operation: "steer"; params: SteerRunRequest } & Pick<
        MutationPromise<SteerCommandResult>,
        "retry"
      >)
  );

export interface RunCommands {
  attach<R extends RunStreamTarget>(
    signal: AbortSignal | undefined,
    request: (options: Pick<RpcCallOptions<R>, "signal" | "observe">) => Promise<R>,
  ): Promise<StreamingResult<R, RunEvent>>;
  open(
    method: "runs.start",
    params: StartRunRequest,
    signal?: AbortSignal,
  ): MutationPromise<RunOpeningResult<StartRunResponse>>;
  open(
    method: "runs.resume",
    params: ResumeRunRequest,
    signal?: AbortSignal,
  ): MutationPromise<RunOpeningResult<ResumeRunResponse>>;
  steer(params: SteerRunRequest, signal?: AbortSignal): MutationPromise<SteerCommandResult>;
  recover(signal?: AbortSignal): Promise<RunCommandRecovery[]>;
}

function openingFromReceipt(receipt: RecordedInputAcceptance): RunOpeningResult<StartRunResponse>;
function openingFromReceipt(receipt: RecordedAcceptance): RunOpeningResult<ResumeRunResponse>;
function openingFromReceipt(receipt: RecordedAcceptance): RunOpeningResult<ResumeRunResponse> {
  const { runId, segmentId, userItemId, sessionId } = receipt;
  return {
    result: { runId, segmentId, ...(userItemId ? { userItemId } : {}) },
    observation: { type: receipt.type === "retired" ? "retired" : "snapshot", sessionId },
  };
}

export function createRunCommands(
  {
    callUnkeyed,
    dispatchCommand,
    openMutation,
  }: Pick<WireCallPath, "callUnkeyed" | "dispatchCommand" | "openMutation">,
  mutationJournal: MutationJournal,
  capabilities: WireCallPathOptions["capabilities"],
): RunCommands {
  const runEventStreamOptions = (signal?: AbortSignal) => ({
    signal,
    replayLimits: capabilities?.()?.limits.runReplay,
  });

  const attachRunStream = async <R extends RunStreamTarget>(
    signal: AbortSignal | undefined,
    request: (options: Pick<RpcCallOptions<R>, "signal" | "observe">) => Promise<R>,
  ): Promise<StreamingResult<R, RunEvent>> => {
    const stream = streamRunEvents(runEventStreamOptions(signal));
    const result = await callOrDispose(stream, () =>
      request({ signal: stream.signal, observe: stream.observe }),
    );
    return { result, events: stream.events };
  };

  const queryAcceptance = <Operation extends GetRunAcceptanceRequest["operation"]>(
    operation: Operation,
    params: WireParams<`runs.${Operation}`>,
    namespace: string,
    key: string,
    signal?: AbortSignal,
  ) => {
    const acknowledgement = wireAcknowledgementCheck(`runs.${operation}`, params);
    return callUnkeyed("runs.getAcceptance", { namespace, key, operation }, { signal })
      .then((receipt) => {
        if (receipt.type === "notRecorded") return receipt;
        const mismatch = acknowledgement?.(receipt);
        if (mismatch !== undefined)
          throw new RpcProtocolError("runs.getAcceptance result", [
            { path: `$.${mismatch}`, detail: "must match the original command" },
          ]);
        if (
          operation !== "resume" &&
          (!receipt.userItemId || (operation === "steer" && !receipt.input?.length))
        )
          throw new RpcProtocolError("runs.getAcceptance result", [
            {
              path: "$",
              detail: `accepted ${operation} omitted its original input identity or content`,
            },
          ]);
        return receipt;
      })
      .catch((cause: unknown) => {
        // A canceled lookup is still a cancellation: the journal's own dispatch
        // record, not this read, decides whether the reservation may be released.
        if (cause instanceof RpcCancellationError) throw cause;
        throw new MutationLookupError(cause);
      });
  };

  async function withAcceptance<T, Operation extends GetRunAcceptanceRequest["operation"]>(
    operation: Operation,
    params: WireParams<`runs.${Operation}`>,
    reservation: MutationReservation,
    signal: AbortSignal | undefined,
    dispatch: () => Promise<T>,
    recorded: (receipt: RecordedAcceptance) => T,
  ): Promise<T> {
    const { namespace, delivery } = reservation.lookup();
    const key = reservation.idempotencyKey;
    if (delivery !== "reserved") {
      const receipt = await queryAcceptance(operation, params, namespace, key, signal);
      if (receipt.type !== "notRecorded") return recorded(receipt);
    }
    try {
      return await dispatch();
    } catch (error) {
      const timedOut =
        signal?.aborted &&
        signal.reason instanceof DOMException &&
        signal.reason.name === "TimeoutError";
      if (!timedOut && (signal?.aborted || !mutationSettlementIsUnknown(error))) throw error;
      // A delivery deadline ends the write. Receipt observation can still establish its outcome.
      const receipt = await queryAcceptance(
        operation,
        params,
        namespace,
        key,
        timedOut ? undefined : signal,
      );
      if (receipt.type === "notRecorded") throw error;
      return recorded(receipt);
    }
  }

  function openRun(
    method: "runs.start",
    params: StartRunRequest,
    signal?: AbortSignal,
    original?: PendingRunCommand,
  ): MutationPromise<RunOpeningResult<StartRunResponse>>;
  function openRun(
    method: "runs.resume",
    params: ResumeRunRequest,
    signal?: AbortSignal,
    original?: PendingRunCommand,
  ): MutationPromise<RunOpeningResult<ResumeRunResponse>>;
  function openRun(
    method: "runs.start" | "runs.resume",
    params: StartRunRequest | ResumeRunRequest,
    signal?: AbortSignal,
    original?: PendingRunCommand,
  ): MutationPromise<RunOpeningResult<ResumeRunResponse>> {
    return openMutation(
      method,
      params,
      async (preparedParams, reservation, attemptSignal) => {
        const operation = method === "runs.start" ? "start" : "resume";
        const opened = await withAcceptance<
          RunOpeningResult<ResumeRunResponse> | { result: ResumeRunResponse },
          "start" | "resume"
        >(
          operation,
          preparedParams,
          reservation,
          attemptSignal,
          async () => {
            const stream = streamRunEvents(runEventStreamOptions(attemptSignal));
            let events: AsyncIterable<RunEvent> | undefined;
            const result = await callOrDispose(stream, () =>
              dispatchCommand(method, preparedParams, reservation, {
                signal: stream.signal,
                observe: (acknowledgement) => {
                  events = stream.events;
                  return stream.observe(acknowledgement);
                },
              }),
            );
            if (events) return { result, observation: { type: "stream", events } };
            stream.dispose();
            return { result };
          },
          openingFromReceipt,
        );
        if ("observation" in opened) return opened;
        const receipt = await queryAcceptance(
          operation,
          preparedParams,
          reservation.lookup().namespace,
          reservation.idempotencyKey,
          attemptSignal,
        );
        if (receipt.type === "notRecorded") {
          throw new MutationLookupError(
            new RpcProtocolError("runs.getAcceptance result", [
              { path: "$.type", detail: "must identify the acknowledged command" },
            ]),
          );
        }
        return { result: opened.result, observation: openingFromReceipt(receipt).observation };
      },
      { signal, original },
    );
  }

  const openSteer = (
    params: SteerRunRequest,
    signal?: AbortSignal,
    original?: PendingRunCommand,
  ): MutationPromise<SteerCommandResult> =>
    openMutation(
      "runs.steer",
      params,
      (prepared, reservation, attemptSignal) =>
        withAcceptance<SteerCommandResult, "steer">(
          "steer",
          prepared,
          reservation,
          attemptSignal,
          async () => ({
            type: "accepted",
            ...(await dispatchCommand("runs.steer", prepared, reservation, {
              signal: attemptSignal,
            })),
          }),
          (receipt) => ({
            type: receipt.type,
            userItemId: (receipt as RecordedInputAcceptance).userItemId,
          }),
        ),
      { signal, original },
    );

  const recover = async (signal?: AbortSignal) =>
    Promise.all(
      mutationJournal.pendingCommands().map(async (command): Promise<RunCommandRecovery> => {
        let observation: RunCommandRecovery["observation"];
        try {
          const acceptance = await queryAcceptance(
            command.operation,
            command.params,
            command.namespace,
            command.idempotencyKey,
            signal,
          );
          observation =
            acceptance.type === "notRecorded"
              ? acceptance
              : { type: "recorded", acceptance, acknowledge: command.acknowledge };
        } catch (cause) {
          observation = { type: "unknown", cause };
        }
        const { idempotencyKey } = command;
        const observed = { idempotencyKey, observation };
        const recorded = observation.type === "recorded" ? observation.acceptance : undefined;
        // A recorded Start or Steer reached this point through the input identity check.
        switch (command.operation) {
          case "start": {
            const receipt =
              recorded &&
              observedMutation(
                idempotencyKey,
                openingFromReceipt(recorded as RecordedInputAcceptance),
              );
            return {
              ...observed,
              operation: "start",
              params: checkRequest("runs.start", cloneJSON(command.params)),
              retry: (options) =>
                receipt ?? openRun("runs.start", command.params, options?.signal, command),
            };
          }
          case "resume": {
            const receipt =
              recorded && observedMutation(idempotencyKey, openingFromReceipt(recorded));
            return {
              ...observed,
              operation: "resume",
              params: checkRequest("runs.resume", cloneJSON(command.params)),
              retry: (options) =>
                receipt ?? openRun("runs.resume", command.params, options?.signal, command),
            };
          }
          case "steer": {
            const receipt =
              recorded &&
              observedMutation<SteerCommandResult>(idempotencyKey, {
                type: recorded.type,
                userItemId: (recorded as RecordedInputAcceptance).userItemId,
              });
            return {
              ...observed,
              operation: "steer",
              params: checkRequest("runs.steer", cloneJSON(command.params)),
              retry: (options) => receipt ?? openSteer(command.params, options?.signal, command),
            };
          }
        }
      }),
    );

  return { attach: attachRunStream, open: openRun, steer: openSteer, recover };
}
