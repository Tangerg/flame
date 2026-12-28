import { MutationLookupError, type MutationPromise } from "./mutation";
import type {
  PluginCommandInput,
  PluginCommandBinding,
  PluginCommandIdentity,
  PluginCommandEntry,
  MutationAttempt,
} from "./mutationJournal";
import type { CallPluginRequest, PluginOutput } from "@flame/runtime-client/wire";
import type { WireCallPath } from "./wireCallPath";
import { lookupPluginCommand } from "./pluginResult";

export interface PluginCommandRecovery extends PluginCommandIdentity {
  readonly state: "recoverable";
  recover<T>(decode: (output: unknown) => T, signal?: AbortSignal): Promise<T>;
  retire(signal?: AbortSignal): Promise<void>;
}

export type PluginCommand =
  (PluginCommandIdentity & { readonly state: "active" }) | PluginCommandRecovery;

export function pluginCommand(
  command: PluginCommandEntry,
  wire: Pick<WireCallPath, "callDirect" | "call">,
): PluginCommand {
  const { idempotencyKey, binding, method, matchesIntent } = command;
  const reference = { idempotencyKey, binding: structuredClone(binding), method, matchesIntent };
  if (command.state === "active") return { ...reference, state: "active" };
  return {
    ...reference,
    state: "recoverable",
    recover: async <T>(decode: (output: unknown) => T, signal?: AbortSignal) => {
      const output = await command
        .reserve("recover")
        .run(
          async (attempt) =>
            (await lookupPluginCommand(wire.callDirect, method, binding, attempt)).output,
          signal,
        );
      return decode(output);
    },
    retire: (signal) =>
      command.reserve("retire").run(async ({ idempotencyKey: key, signal }) => {
        try {
          const retired = await wire.call("commands.retire", { key }, signal);
          if (retired.key !== key) throw new Error("retirement does not identify original command");
        } catch (error) {
          throw new MutationLookupError(error);
        }
      }, signal),
  };
}

export interface InvokePluginOptions {
  signal?: AbortSignal;
  idempotencyKey?: string;
  waitMs?: number;
}
function deliverCommand(
  wire: WireCallPath,
  request: CallPluginRequest,
  attempt: MutationAttempt,
  waitMs?: number,
) {
  return attempt.needsLookup
    ? lookupPluginCommand(wire.callDirect, "plugins.call", request, attempt)
    : wire.dispatchCommand("plugins.call", request, attempt, { waitMs });
}

export function invokePluginCommand(
  wire: WireCallPath,
  request: CallPluginRequest,
  { signal, idempotencyKey, waitMs }: InvokePluginOptions = {},
): MutationPromise<PluginOutput> {
  return wire.openMutation(
    "plugins.call",
    request,
    (prepared, attempt) => deliverCommand(wire, prepared, attempt, waitMs),
    { signal, requestedKey: idempotencyKey },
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
  const reply = await reservation.run((attempt) => deliverCommand(wire, request, attempt), signal);
  return decode(reply.output);
}
