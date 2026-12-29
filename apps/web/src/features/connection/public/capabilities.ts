import { type RuntimeAccess, useRuntime } from "./runtime";
export function useRuntimeCapability(
  capability: Parameters<RuntimeAccess["capabilities"]["hasCapability"]>[0],
): boolean {
  return useRuntime().capabilities.useCapability(capability);
}
export function runtimeCapability(
  runtime: RuntimeAccess,
  capability: Parameters<RuntimeAccess["capabilities"]["hasCapability"]>[0],
): boolean {
  return runtime.capabilities.hasCapability(capability);
}
