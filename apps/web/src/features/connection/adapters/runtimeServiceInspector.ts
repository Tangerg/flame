import {
  RUNTIME_WATCH_METHOD,
  type FlameClient,
  type SidecarClient,
  type ReadinessStatus,
  type ServerCapabilities,
} from "@flame/runtime-client";
import type { RuntimeConnectionInspector } from "@/features/connection/application/runtimeService";

/** Inspects one endpoint with its own authenticated client and public health checks. */
export function runtimeServiceInspector({
  endpoint,
  client,
  sidecar,
}: {
  endpoint: string;
  client: FlameClient;
  sidecar: SidecarClient;
}): RuntimeConnectionInspector<ServerCapabilities> {
  return {
    async inspect(signal) {
      const cohort = new AbortController();
      const linkedSignal = AbortSignal.any([signal, cohort.signal]);
      let liveness: Awaited<ReturnType<typeof sidecar.liveness>>;
      let readiness: ReadinessStatus;
      let discovery: Awaited<ReturnType<typeof client.runtime.describe>>;
      try {
        // Own every sibling even when an adapter throws before returning its promise.
        [liveness, readiness, discovery] = await Promise.all([
          Promise.resolve().then(() => sidecar.liveness(linkedSignal)),
          Promise.resolve().then(() => sidecar.readiness(linkedSignal)),
          Promise.resolve().then(() => client.runtime.describe(linkedSignal)),
        ]);
      } catch (error) {
        cohort.abort();
        throw error;
      }
      if (!liveness.live || readiness.ready !== (readiness.state === "ready")) {
        throw new Error("Invalid Runtime health response");
      }
      if (!discovery.methods.includes(RUNTIME_WATCH_METHOD)) {
        throw new Error("Runtime does not support catalog observation");
      }
      const processGeneration = discovery.instanceId;
      return {
        processGeneration,
        endpoint,
        service: {
          server: { name: "flame", version: discovery.build },
          revision: discovery.revision,
          health: readiness.ready ? "ready" : "unhealthy",
        },
        capabilities: discovery,
      };
    },
  };
}
