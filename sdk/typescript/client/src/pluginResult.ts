import { inspectCommand, refused } from "./commandResult";
import type {
  CommandDecision,
  InvocationTarget,
  PluginFailure,
  PluginOutput,
} from "@flame/runtime-client/wire";
import { canonicalJSON } from "@frame/sdk/json";
import { validateWire } from "./generated/wire.validate.generated";
import { failureMessage, isErrorType, OperationFailure, RpcProtocolError } from "./errors";
import { MutationLookupError } from "./mutation";
import type { PluginDeliveryMethod } from "./request";
import type { MutationReservation } from "./mutationJournal";
import type { WireCallPath } from "./wireCallPath";

function mismatch(path: string): never {
  throw new RpcProtocolError("plugin command", [
    { path, detail: "does not match the original invocation" },
  ]);
}

export function pluginRefusal(
  plugin: PluginFailure,
  binding: InvocationTarget,
  receipt?: CommandDecision["receipt"],
) {
  if (
    plugin.operation !== binding.operation ||
    canonicalJSON(plugin.source) !== canonicalJSON(binding.source)
  )
    mismatch("failure.plugin");
  return new OperationFailure(plugin.code, plugin.message, plugin, receipt);
}

export function pluginError(error: unknown, binding: InvocationTarget) {
  if (isErrorType(error, "plugin_refused") && error.data.plugin)
    return pluginRefusal(error.data.plugin, binding, error.receipt);
  return error;
}

export function pluginDecision(decision: CommandDecision, binding: InvocationTarget): PluginOutput {
  const { state, value, failure } = decision;
  if (state === "failed") {
    if (value !== undefined) mismatch("value");
    if (failure?.code === "outcome_unknown") return refused(failure, decision.receipt);
    if (failure?.code !== "plugin_refused" || failure.recovery !== "review") mismatch("failure");
    if (failure.plugin) throw pluginRefusal(failure.plugin, binding, decision.receipt);
    throw new OperationFailure(failure.code, failureMessage(failure), undefined, decision.receipt);
  }
  if (state === "unconfirmed" || state === "pending") throw MutationLookupError.observed(decision);
  if (state !== "done" || failure) mismatch("state");
  const violations = validateWire("PluginOutput", value);
  if (violations.length) throw new RpcProtocolError("plugin command value", violations);
  return value as PluginOutput;
}

// After dispatch only the originally bound provider can establish an outcome.
export async function lookupPluginCommand(
  wire: Pick<WireCallPath, "callDirect">,
  method: PluginDeliveryMethod,
  binding: InvocationTarget,
  reservation: MutationReservation,
  signal?: AbortSignal,
): Promise<PluginOutput> {
  const scope = reservation.lookup().namespace;
  const key = reservation.idempotencyKey;
  const result = await inspectCommand(wire.callDirect, method, key, scope, signal, binding);
  if (!result.decision) throw MutationLookupError.observed(result);
  return pluginDecision(result.decision, binding);
}
