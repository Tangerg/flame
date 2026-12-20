import { PROTOCOL_VERSION } from "@flame/runtime-client";
import { type VisualClient } from "./client";
import { type RuntimeServiceSnapshot } from "@/features/connection/application/runtimeService";
export function installVisualRuntimeServiceStatusPort(
  visual: VisualClient,
  phase: RuntimeServiceSnapshot["phase"] = "ready",
): void {
  const snapshot = {
    phase,
    observation: {
      server: { name: "flame-runtime", version: "0.0.0-visual" },
      revision: PROTOCOL_VERSION,
      health: "ready",
    },
    failure: null,
  } satisfies RuntimeServiceSnapshot;

  visual.projection.store.setState({ service: snapshot });
}
