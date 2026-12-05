import { type RuntimeServiceSnapshot } from "@/features/connection/application/runtimeService";
import { type RuntimeAccess, useRuntime } from "@/features/connection/public/runtime";
import { runtimeServiceAcceptsCommands } from "@/features/connection/application/runtimeCommandAvailability";
export type {
  RuntimeServicePhase,
  RuntimeServiceSnapshot,
} from "@/features/connection/application/runtimeService";
export { isRuntimeAuthenticationFailure } from "@/features/connection/application/runtimeService";
export function useRuntimeServiceStatus() {
  return useRuntime().status.useSnapshot();
}
export function runtimeTokenProblem(service: RuntimeServiceSnapshot, hasToken: boolean) {
  if (service.failure?.reason !== "unauthenticated") return null;
  return hasToken ? "runtime.connection.tokenRejected" : "runtime.connection.tokenRequired";
}
export function useRuntimeCommandsAvailable(): boolean {
  return runtimeServiceAcceptsCommands(useRuntimeServiceStatus());
}
export function runtimeCommandsAvailable(runtime: RuntimeAccess): boolean {
  return runtimeServiceAcceptsCommands(runtime.status.snapshot());
}
