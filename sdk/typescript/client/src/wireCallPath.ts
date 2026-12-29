import { readMethodResult, type RpcCallOptions, type RpcClient } from "./client";
import { inspectCommand, decisionValue } from "./commandResult";
import { cloneJSON } from "@frame/sdk/json";
import { RpcCancellationError } from "./errors";
import { readRunAdmission, RunHistoryRemovedError } from "./runAdmission";
import { pluginError } from "./pluginResult";
import { checkRequest, isPluginDeliveryMethod, type PluginDeliveryMethod } from "./request";
import { isUnrecordedRefusal, MutationLookupError, type MutationPromise } from "./mutation";
import type { MutationAttempt, MutationJournal, MutationReservation } from "./mutationJournal";
import {
  isRuntimeCommandMethod,
  type PendingRuntimeCommand,
  type RuntimeCommandMethod,
  type ReviewIntent,
  type CommandMethod,
  type WireCommand,
} from "./mutationJournalEntry";
import { requireCapabilities } from "./preflight";
import type { DispatchPhase } from "./durableMutationJournal";
import { createAutoPagingPromise, type AutoPagingPromise, type CursorPage } from "./pagination";
import type { ServerCapabilities } from "@flame/runtime-client/wire";
import {
  WIRE_METHOD_POLICY,
  isWireStreamingMethodName,
  wireAcknowledgementCheck,
  wireMethodRequiresIdempotency,
  wireMethodIsPaginated,
  wireMethodReturnsValue,
  type WireMethodName,
  type WireMutationMethodName,
  type WirePaginatedMethodName,
  type WireParams,
  type WireResult,
} from "@flame/runtime-client/methods";

type CommandCallOptions<M extends CommandMethod> = Omit<
  RpcCallOptions<M>,
  "idempotencyKey" | "idempotencyNamespace" | "beforeDispatch"
>;

type CommandDispatch = <M extends CommandMethod>(
  method: M,
  params: WireParams<M>,
  attempt: MutationAttempt,
  options?: CommandCallOptions<M>,
) => Promise<WireResult<M>>;

type PaginatedWireCall<M extends WirePaginatedMethodName> =
  WireResult<M> extends CursorPage ? AutoPagingPromise<WireResult<M>> : never;

type WireCallResult<M extends WireMethodName> = M extends WirePaginatedMethodName
  ? PaginatedWireCall<M>
  : M extends WireMutationMethodName
    ? MutationPromise<WireResult<M>>
    : Promise<WireResult<M>>;

export interface WireCallPathOptions {
  capabilities?: () => ServerCapabilities | null | undefined;
  mutationJournal: MutationJournal;
}

export interface WireCallPath {
  call<M extends WireMethodName>(
    method: M,
    params: WireParams<M>,
    signal?: AbortSignal,
  ): WireCallResult<M>;
  /**
   * Realm control keeps recovery keys in the original loader. Resume tokens
   * and grants must not be captured in the ordinary mutation journal.
   */
  callDirect: RpcClient["call"];
  queryJSON: RpcClient["callJSON"];
  dispatchCommand: CommandDispatch;
  openMutation: OpenMutation;
  retryCommand<M extends RuntimeCommandMethod>(
    method: M,
    identity: Pick<PendingRuntimeCommand, "idempotencyKey" | "namespace">,
    params: WireParams<M>,
    signal?: AbortSignal,
  ): MutationPromise<WireResult<M>>;
  capturePluginCommand: MutationJournal["capturePluginCommand"];
}

interface OriginalMutation {
  reserve(preparedParams: unknown): MutationReservation;
}

type MutationOpeningOptions = {
  signal?: AbortSignal;
  reviewIntent?: ReviewIntent;
} & (
  | { original: OriginalMutation; requestedKey?: never }
  | { original?: undefined; requestedKey?: string }
);

type OpenMutation = <M extends CommandMethod, Result>(
  method: M,
  params: WireParams<M>,
  execute: (preparedParams: WireParams<M>, attempt: MutationAttempt) => Promise<Result>,
  options?: MutationOpeningOptions,
) => MutationPromise<Result>;

function captureRequest<M extends WireMethodName>(method: M, params: unknown) {
  return checkRequest(method, cloneJSON(params));
}

export function createWireCallPath(client: RpcClient, options: WireCallPathOptions): WireCallPath {
  const admitDirect = <M extends WireMethodName>(method: M, prepared: WireParams<M>) => {
    requireCapabilities(method, prepared, options.capabilities?.());
    return prepared;
  };

  const send: RpcClient["call"] = (method, prepared, callOptions) => {
    const result = client.call(method, prepared, callOptions);
    if (!isPluginDeliveryMethod(method)) return result;
    return result.catch((error: unknown) => {
      throw pluginError(error, prepared as WireParams<PluginDeliveryMethod>);
    });
  };

  const callDirect: RpcClient["call"] = async (method, params, callOptions) => {
    const request = captureRequest(method, params);
    return send(method, admitDirect(method, request), callOptions);
  };

  const queryJSON: WireCallPath["queryJSON"] = async (method, params, callOptions) => {
    if (
      isWireStreamingMethodName(method) ||
      !wireMethodReturnsValue(method) ||
      WIRE_METHOD_POLICY[method].operation === "command" ||
      wireMethodRequiresIdempotency(method)
    ) {
      throw new TypeError("exact JSON delivery requires a unary query result");
    }
    const query = captureRequest(method, params);
    return client.callJSON(method, admitDirect(method, query), callOptions);
  };

  // A reservation can outlive the capabilities observed when it was admitted.
  const dispatchCommand: CommandDispatch = async <M extends CommandMethod>(
    method: M,
    prepared: WireParams<M>,
    attempt: MutationAttempt,
    callOptions?: CommandCallOptions<M>,
  ) => {
    const { namespace: idempotencyNamespace, idempotencyKey, signal } = attempt;
    // Start, Respond and Steer look up their own admission. Cancel shares the
    // Run owner on the wire but uses the ordinary command journal here.
    if (attempt.needsLookup && isRuntimeCommandMethod(method)) {
      const lookup = await inspectCommand(
        callDirect,
        method,
        idempotencyKey,
        idempotencyNamespace,
        signal,
      );
      if (lookup.state !== "absent") {
        if (method === "runs.cancel") {
          const { receipt, admission } = readRunAdmission(
            prepared as WireParams<"runs.cancel">,
            lookup,
          );
          if (admission.status === "retired") throw new RunHistoryRemovedError(admission, receipt);
        }
        if (!lookup.decision) throw MutationLookupError.observed(lookup);
        return readMethodResult(
          method,
          decisionValue(lookup.decision),
          wireAcknowledgementCheck(method, prepared),
          "value",
          lookup.receipt?.requestId,
        ) as WireResult<M>;
      }
    }
    let phase: DispatchPhase | undefined;
    try {
      return await send(method, prepared, {
        signal,
        ...callOptions,
        idempotencyKey,
        idempotencyNamespace,
        beforeDispatch: () => {
          phase = attempt.markDispatched();
        },
      });
    } catch (error) {
      if (phase === "replay" && isUnrecordedRefusal(error)) {
        throw new MutationLookupError(error);
      }
      throw error;
    }
  };

  const openMutation = <M extends CommandMethod, Result>(
    method: M,
    params: unknown,
    execute: (preparedParams: WireParams<M>, attempt: MutationAttempt) => Promise<Result>,
    opening: MutationOpeningOptions = {},
  ): MutationPromise<Result> => {
    const { signal, requestedKey, original } = opening;
    if (!original && signal?.aborted) throw new RpcCancellationError(signal.reason);
    const request = { method, params: captureRequest(method, params) };
    const reservation = original
      ? original.reserve(request.params)
      : options.mutationJournal.reserve(request as WireCommand, requestedKey, opening.reviewIntent);
    return reservation.run((attempt) => execute(request.params, attempt), signal);
  };

  const retryCommand: WireCallPath["retryCommand"] = (method, identity, params, signal) => {
    const command: PendingRuntimeCommand = {
      method,
      idempotencyKey: identity.idempotencyKey,
      namespace: identity.namespace,
    };
    return openMutation(
      method,
      params,
      (prepared, attempt) => dispatchCommand(method, prepared, attempt),
      {
        signal,
        original: {
          reserve: (prepared) => options.mutationJournal.recoverRuntimeCommand(command, prepared),
        },
      },
    );
  };

  const paginate = (method: WirePaginatedMethodName, params: unknown, signal?: AbortSignal) => {
    const query = captureRequest(method, params);
    return createAutoPagingPromise((cursor) => {
      const page = cursor === undefined ? query : { ...query, cursor };
      return client.call(method, admitDirect(method, page), { signal });
    }, query.cursor);
  };

  const call = <M extends WireMethodName>(
    method: M,
    params: WireParams<M>,
    signal?: AbortSignal,
  ): WireCallResult<M> => {
    if (wireMethodIsPaginated(method)) {
      return paginate(method, params, signal) as WireCallResult<M>;
    }
    if (!wireMethodRequiresIdempotency(method)) {
      return callDirect(method, params, { signal }) as WireCallResult<M>;
    }
    return openMutation(
      method,
      params,
      (prepared, attempt) => dispatchCommand(method, prepared, attempt),
      { signal },
    ) as WireCallResult<M>;
  };

  return {
    call,
    callDirect,
    queryJSON,
    dispatchCommand,
    openMutation,
    retryCommand,
    capturePluginCommand: options.mutationJournal.capturePluginCommand.bind(
      options.mutationJournal,
    ),
  };
}
