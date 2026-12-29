import { PROBLEM_RECOVERY, type ServerCapabilities } from "@flame/runtime-client/wire";
import {
  WIRE_CAPABILITY_POLICY,
  type WireCapabilityCondition,
  type WireFeature,
  type WireMethodName,
} from "@flame/runtime-client/methods";
import { RpcError } from "./errors";

export function requireCapabilities(
  method: WireMethodName,
  params: unknown,
  capabilities: ServerCapabilities | null | undefined,
): void {
  const rules = WIRE_CAPABILITY_POLICY[method];
  if (!rules || !capabilities) return;

  const missing: WireFeature[] = [];
  for (const rule of rules) {
    if (rule.when && !rule.when.every((condition) => matches(condition, params))) continue;
    for (const feature of rule.requires) {
      if (!capabilities.features.includes(feature) && !missing.includes(feature)) {
        missing.push(feature);
      }
    }
  }
  if (missing.length === 0) return;
  throw new RpcError({
    message: `${method} requires ${missing.join(", ")}`,
    code: "capability_unavailable",
    recovery: PROBLEM_RECOVERY.capability_unavailable,
    recorded: false,
    ref: missing.length === 1 ? { type: "feature", id: missing[0]! } : undefined,
  });
}

function matches(condition: WireCapabilityCondition, params: unknown): boolean {
  const value = lookup(params, condition.field);
  switch (condition.operator) {
    case "present":
      return value !== undefined;
    case "equals":
      return value === condition.value;
    case "true":
      return value === true;
  }
}

function lookup(params: unknown, path: string): unknown {
  let value = params;
  for (const segment of path.split(".")) {
    if (typeof value !== "object" || value === null || !Object.hasOwn(value, segment)) {
      return undefined;
    }
    value = (value as Record<string, unknown>)[segment];
  }
  return value;
}
