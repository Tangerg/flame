import { type FlameClient, type SidecarClient } from "@flame/runtime-client";
import {
  type ReadinessStatus,
  type RuntimeInfo,
  type ServerCapabilities,
} from "@flame/runtime-client";
import { type RuntimeConnectionInspector } from "@/features/connection/application/runtimeService";
export function runtimeServiceInspector(
  capture: () => { endpoint: string; client: FlameClient; sidecar: SidecarClient },
): RuntimeConnectionInspector<ServerCapabilities> {
  return {
    async inspect(signal) {
      const { endpoint, client, sidecar } = capture();
      const cohort = new AbortController();
      const linkedSignal = AbortSignal.any([signal, cohort.signal]);
      let info: RuntimeInfo;
      let liveness: Awaited<ReturnType<typeof sidecar.liveness>>;
      let readiness: ReadinessStatus;
      let discovery: Awaited<ReturnType<typeof client.runtime.describe>>;
      try {
        // Own every sibling even when an adapter throws before returning its promise.
        [info, liveness, readiness, discovery] = await Promise.all([
          Promise.resolve().then(() => sidecar.info(linkedSignal)),
          Promise.resolve().then(() => sidecar.liveness(linkedSignal)),
          Promise.resolve().then(() => sidecar.readiness(linkedSignal)),
          Promise.resolve().then(() => client.runtime.describe(linkedSignal)),
        ]);
      } catch (error) {
        cohort.abort();
        throw error;
      }
      if (
        info.product !== "flame" ||
        info.revision !== discovery.revision ||
        info.build !== discovery.build
      )
        throw new Error("Runtime info and discovery identify different builds");
      if (!liveness.live || readiness.ready !== (readiness.state === "ready"))
        throw new Error("Invalid Runtime health response");
      const processGeneration = discovery.instanceId;
      return {
        processGeneration,
        endpoint,
        service: {
          server: { name: discovery.name, version: info.build },
          revision: info.revision,
          health: readiness.ready ? "ready" : "unhealthy",
        },
        capabilities: discovery,
      };
    },
  };
}
