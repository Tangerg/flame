import type { RuntimeServiceSnapshot } from "@/features/connection/application/runtimeService";
import { type RuntimeAccess, useRuntime, useRuntimeEndpoint, useRuntimeProcess } from "./runtime";
import { runtimeServiceAcceptsCommands } from "@/features/connection/application/runtimeCommandAvailability";
import { useHeld } from "@/lib/useHeld";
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
/** What keeps the window out until someone changes something, where trying again does not help. */
export function runtimeRefusal(service: RuntimeServiceSnapshot, hasToken: boolean) {
  if (service.failure?.reason === "incompatible") return "runtime.connection.incompatible";
  return runtimeTokenProblem(service, hasToken);
}
/** Whether the window has a Runtime to show, still waits for its first one, or has to say how to reach it. */
export type RuntimePresence = "reached" | "awaited" | "missing";

// A Runtime on this computer answers well within this.
const FIRST_ANSWER_MS = 800;

export function useRuntimePresence(): RuntimePresence {
  const service = useRuntimeServiceStatus();
  const hasToken = useRuntimeEndpoint((endpoint) => endpoint.hasRuntimeAccessToken());
  const reached = useRuntimeProcess() !== null;
  const late = useHeld(!reached, FIRST_ANSWER_MS);
  if (reached) return "reached";
  return late || runtimeRefusal(service, hasToken) ? "missing" : "awaited";
}
export function useRuntimeCommandsAvailable(): boolean {
  return runtimeServiceAcceptsCommands(useRuntimeServiceStatus());
}
/** Most gaps close by themselves before anyone has to hear of them. */
export const WORTH_SAYING_MS = 800;

/** The connection has been gone for long enough to say so. */
export function useRuntimeAway(): boolean {
  return useHeld(!useRuntimeCommandsAvailable(), WORTH_SAYING_MS);
}
export function runtimeCommandsAvailable(runtime: RuntimeAccess): boolean {
  return runtimeServiceAcceptsCommands(runtime.status.snapshot());
}
