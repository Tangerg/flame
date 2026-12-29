import type { RuntimeServiceSnapshot } from "./runtimeService";
export function runtimeServiceAcceptsCommands(snapshot: RuntimeServiceSnapshot): boolean {
  return (
    snapshot.observation?.health === "ready" &&
    (snapshot.phase === "ready" || snapshot.phase === "checking")
  );
}
