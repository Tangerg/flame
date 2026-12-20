import { createMutationPromise, MutationLookupError, type MutationPromise } from "./mutation";
import type {
  PluginCommandInput,
  PluginCommandBinding,
  PluginCommandIdentity,
  PluginCommandReservation,
  ActivePluginCommand,
  MutationReservation,
} from "./mutationJournal";
import type { CallPluginRequest, PluginOutput } from "@flame/runtime-client/wire";
import type { WireCallPath } from "./wireCallPath";
import { lookupPluginCommand, pluginError } from "./pluginResult";

export interface PluginCommandRecovery extends PluginCommandIdentity {
  readonly state: "recoverable";
  recover<T>(decode: (output: unknown) => T, signal?: AbortSignal): Promise<T>;
  retire(signal?: AbortSignal): Promise<void>;
}

export type PluginCommand = ActivePluginCommand | PluginCommandRecovery;

export function pluginCommandRecovery(
  command: PluginCommandReservation,
  wire: Pick<WireCallPath, "callDirect" | "call">,
): PluginCommandRecovery {
  return {
    idempotencyKey: command.idempotencyKey,
    binding: command.binding,
    method: command.method,
    state: command.state,
    matchesIntent: command.matchesIntent,
    recover: async <T>(decode: (output: unknown) => T, signal?: AbortSignal) => {
      const reservation = command.reserve("recover");
      return reservation
        .track(() =>
          createMutationPromise(
            async (_, attempt) =>
              (
                await lookupPluginCommand(
                  wire,
                  command.method,
                  command.binding,
                  reservation,
                  attempt.signal,
                )
              ).output,
            command.idempotencyKey,
            { signal },
          ),
        )
        .then(decode);
    },
    retire: (signal) => {
      const reservation = command.reserve("retire");
      return reservation.track(() =>
        createMutationPromise<void>(
          async (key, attempt) => {
            reservation.authorizeDispatch();
            try {
              const retired = await wire.call(
                "commands.retire",
                { key },
                { signal: attempt.signal },
              );
              if (retired.key !== key)
                throw new Error("retirement does not identify original command");
            } catch (error) {
              throw new MutationLookupError(error);
            }
          },
          command.idempotencyKey,
          { signal },
        ),
      );
    },
  };
}

export interface InvokePluginOptions {
  signal?: AbortSignal;
  idempotencyKey?: string;
  waitMs?: number;
}
export function invokePluginCommand(
  wire: WireCallPath,
  request: CallPluginRequest,
  options?: InvokePluginOptions,
  original?: MutationReservation,
): MutationPromise<PluginOutput> {
  return wire.openMutation(
    "plugins.call",
    request,
    (prepared, reservation, signal) => {
      if (reservation.lookup().delivery !== "reserved")
        return lookupPluginCommand(wire, "plugins.call", prepared, reservation, signal);
      return wire
        .dispatchCommand("plugins.call", prepared, reservation, { signal, waitMs: options?.waitMs })
        .catch((error: unknown) => {
          throw pluginError(error, prepared);
        });
    },
    original
      ? { signal: options?.signal, original: { reserve: () => original } }
      : { signal: options?.signal, requestedKey: options?.idempotencyKey },
  );
}

export async function callPluginCommand<T>(
  wire: WireCallPath,
  intent: string,
  input: PluginCommandInput,
  prepare: () => Promise<PluginCommandBinding>,
  decode: (output: unknown) => T,
  signal?: AbortSignal,
): Promise<T> {
  const { request, reservation } = await wire.capturePluginCommand(
    "plugins.call",
    intent,
    input,
    prepare,
    signal,
  );
  const reply = await invokePluginCommand(wire, request, { signal }, reservation);
  return decode(reply.output);
}
