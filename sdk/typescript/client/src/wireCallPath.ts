import {
  readMethodResult,
  type ResultDelivery,
  type RpcCallOptions,
  type RpcClient,
} from "./client";
import { inspectCommand, decisionValue } from "./commandResult";
import { cloneJSON } from "@frame/sdk/json";
import { RpcCancellationError } from "./errors";
import { readRunAdmission, RunHistoryRemovedError } from "./runAdmission";
import { checkRequest, type PluginDeliveryMethod } from "./request";
import {
  createMutationPromise,
  isUnrecordedRefusal,
  MutationLookupError,
  type MutationPromise,
} from "./mutation";
import type {
  MutationJournal,
  MutationReservation,
  PluginCommandInput,
  PluginCommandBinding,
} from "./mutationJournal";
import {
  isRuntimeCommandMethod,
  type PendingRuntimeCommand,
  type RuntimeCommandMethod,
  type ReviewIntent,
} from "./mutationJournalEntry";
import { requireCapabilities } from "./preflight";
import type { DispatchPhase } from "./durableMutationJournal";
import {
  createAutoPagingPromise,
  SDK_PAGINATION_POLICY,
  type AutoPagingPromise,
  type CursorPage,
} from "./pagination";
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

type CommandCallOptions<Result> = Omit<
  RpcCallOptions<Result>,
  "idempotencyKey" | "idempotencyNamespace" | "beforeDispatch"
>;

type CommandDispatch = <M extends WireMethodName>(
  method: M,
  params: WireParams<M>,
  reservation: MutationReservation,
  options?: CommandCallOptions<WireResult<M>>,
) => Promise<WireResult<M>>;

type WireInvokeResult<M extends WireMethodName> = M extends WireMutationMethodName
  ? MutationPromise<WireResult<M>>
  : Promise<WireResult<M>>;

type WireInvoke = <M extends WireMethodName>(
  method: M,
  params: WireParams<M>,
  options?: RpcCallOptions<WireResult<M>>,
) => WireInvokeResult<M>;

type PaginatedWireCall<M extends WirePaginatedMethodName> =
  WireResult<M> extends CursorPage ? AutoPagingPromise<WireResult<M>> : never;

type WireCallResult<M extends WireMethodName> = M extends WirePaginatedMethodName
  ? PaginatedWireCall<M>
  : M extends WireMutationMethodName
    ? MutationPromise<WireResult<M>>
    : Promise<WireResult<M>>;

export type WireCall = <M extends WireMethodName>(
  method: M,
  params: WireParams<M>,
  options?: RpcCallOptions<WireResult<M>>,
) => WireCallResult<M>;

export interface WireCallPathOptions {
  capabilities?: () => ServerCapabilities | null | undefined;
  mutationJournal: MutationJournal;
}

export interface WireCallPath {
  call: WireCall;
  // Realm control keeps recovery keys in the original loader. Resume tokens
  // and grants must not be captured in the ordinary mutation journal.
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
  capturePluginCommand(
    method: PluginDeliveryMethod,
    intent: string,
    input: PluginCommandInput,
    prepare: () => Promise<PluginCommandBinding>,
    signal?: AbortSignal,
  ): ReturnType<MutationJournal["capturePluginCommand"]>;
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

type OpenMutation = <M extends WireMethodName, Result>(
  method: M,
  params: WireParams<M>,
  execute: (
    preparedParams: WireParams<M>,
    reservation: MutationReservation,
    signal?: AbortSignal,
  ) => Promise<Result>,
  options?: MutationOpeningOptions,
) => MutationPromise<Result>;

export function createWireCallPath(client: RpcClient, options: WireCallPathOptions): WireCallPath {
  const prepareDirect = <M extends WireMethodName>(
    method: M,
    params: WireParams<M>,
    delivery: ResultDelivery = "value",
  ) => {
    const prepared = checkRequest(method, cloneJSON(params));
    if (
      delivery === "json" &&
      (isWireStreamingMethodName(method) ||
        !wireMethodReturnsValue(method) ||
        WIRE_METHOD_POLICY[method].operation === "command" ||
        wireMethodRequiresIdempotency(method))
    )
      throw new TypeError("exact JSON delivery requires a unary query result");
    requireCapabilities(method, prepared, options.capabilities?.());
    return prepared;
  };

  const callDirect: RpcClient["call"] = async (method, params, callOptions) =>
    client.call(method, prepareDirect(method, params), callOptions);

  const queryJSON: WireCallPath["queryJSON"] = async (method, params, callOptions) =>
    client.callJSON(method, prepareDirect(method, params, "json"), callOptions);

  // A reservation can outlive the capabilities observed when it was admitted.
  const dispatchCommand: CommandDispatch = async <M extends WireMethodName>(
    method: M,
    params: WireParams<M>,
    reservation: MutationReservation,
    callOptions?: CommandCallOptions<WireResult<M>>,
  ) => {
    const prepared = checkRequest(method, params);
    const { namespace: idempotencyNamespace, delivery } = reservation.lookup();
    const owner = WIRE_METHOD_POLICY[method].idempotency;
    // Start, Respond and Steer look up their own admission. Cancel shares the
    // Run owner on the wire but uses the ordinary command journal here.
    if (delivery !== "reserved" && owner !== "ownerPlugin" && isRuntimeCommandMethod(method)) {
      const lookup = await inspectCommand(
        callDirect,
        method,
        reservation.idempotencyKey,
        idempotencyNamespace,
        callOptions?.signal,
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
    // Retention bounds another dispatch, never observation of the original decision.
    reservation.authorizeDispatch();
    let phase: DispatchPhase | undefined;
    try {
      return await client.call(method, prepared, {
        ...callOptions,
        idempotencyKey: reservation.idempotencyKey,
        idempotencyNamespace,
        beforeDispatch: () => {
          phase = reservation.markDispatched();
        },
      });
    } catch (error) {
      if (phase === "replay" && isUnrecordedRefusal(error)) {
        throw new MutationLookupError(error);
      }
      throw error;
    }
  };

  const openMutation = <M extends WireMethodName, Result>(
    method: M,
    params: WireParams<M>,
    execute: (
      preparedParams: WireParams<M>,
      reservation: MutationReservation,
      signal?: AbortSignal,
    ) => Promise<Result>,
    opening: MutationOpeningOptions = {},
  ): MutationPromise<Result> => {
    const { signal, requestedKey, original } = opening;
    if (!original && signal?.aborted) throw new RpcCancellationError(signal.reason);
    const preparedParams = checkRequest(method, cloneJSON(params));
    const reservation = original
      ? original.reserve(preparedParams)
      : options.mutationJournal.reserve(method, preparedParams, requestedKey, opening.reviewIntent);
    const create = () =>
      createMutationPromise(
        (_, attempt) => execute(preparedParams, reservation, attempt.signal),
        reservation.idempotencyKey,
        { signal },
      );
    return reservation.track(create);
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
      (prepared, reservation, attemptSignal) =>
        dispatchCommand(method, prepared, reservation, { signal: attemptSignal }),
      {
        signal,
        original: {
          reserve: (prepared) => options.mutationJournal.recoverRuntimeCommand(command, prepared),
        },
      },
    );
  };

  const invoke = (<M extends WireMethodName>(
    method: M,
    params: WireParams<M>,
    callOptions?: RpcCallOptions<WireResult<M>>,
  ): WireInvokeResult<M> => {
    if (!wireMethodRequiresIdempotency(method)) {
      return callDirect(method, params, callOptions) as WireInvokeResult<M>;
    }
    const { signal, idempotencyKey, ...stableCallOptions } = callOptions ?? {};
    return openMutation(
      method,
      params,
      (preparedParams, reservation, attemptSignal) =>
        dispatchCommand(method, preparedParams, reservation, {
          ...stableCallOptions,
          signal: attemptSignal,
        }),
      { signal, requestedKey: idempotencyKey },
    ) as WireInvokeResult<M>;
  }) as WireInvoke;

  const call = (<M extends WireMethodName>(
    method: M,
    params: WireParams<M>,
    callOptions?: RpcCallOptions<WireResult<M>>,
  ): WireCallResult<M> => {
    if (wireMethodIsPaginated(method)) {
      const query = checkRequest(method, cloneJSON(params));
      const initialCursor = (query as { cursor?: string }).cursor;
      return createAutoPagingPromise<CursorPage>(
        (cursor) => {
          const continuation = { ...query, cursor } as WireParams<M> & {
            cursor?: string;
          };
          if (cursor === undefined) delete continuation.cursor;
          return invoke<M>(method, continuation, callOptions) as unknown as Promise<CursorPage>;
        },
        SDK_PAGINATION_POLICY,
        initialCursor,
      ) as unknown as WireCallResult<M>;
    }
    return invoke(method, params, callOptions) as WireCallResult<M>;
  }) as WireCall;

  const capturePluginCommand: WireCallPath["capturePluginCommand"] = (
    method,
    intent,
    input,
    prepare,
    signal,
  ) => options.mutationJournal.capturePluginCommand(method, intent, input, prepare, signal);

  return {
    call,
    callDirect,
    queryJSON,
    dispatchCommand,
    openMutation,
    retryCommand,
    capturePluginCommand,
  };
}
