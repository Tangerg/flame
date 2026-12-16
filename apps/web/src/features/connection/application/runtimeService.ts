import { RpcTransportError, type WireFeature } from "@flame/runtime-client";
import { ASYNC_OWNERSHIP_RETIRED, settleBeforeDeadline } from "@/lib/asyncOwnership";
import { cappedExponentialBackoffMs } from "@/lib/backoff";
export type RuntimeServiceHealth = "ready" | "degraded" | "unhealthy";

export interface RuntimeServiceObservation {
  server: { name: string; version: string };
  protocolVersion: string;
  health: RuntimeServiceHealth;
  checks: Record<string, RuntimeServiceHealth>;
}

type RuntimeProcessGeneration = string;

export interface RuntimeConnectionInspection<Capabilities> {
  processGeneration: RuntimeProcessGeneration;
  endpoint: string;
  service: RuntimeServiceObservation;
  capabilities: Capabilities;
}

export interface RuntimeConnectionInspector<Capabilities> {
  inspect(signal: AbortSignal): Promise<RuntimeConnectionInspection<Capabilities>>;
}

interface RuntimeServiceSink<Capabilities> {
  checking(): void;
  replace(inspection: RuntimeConnectionInspection<Capabilities>): void;
  unavailable(failure: RuntimeServiceFailure): void;
}

export type RuntimeServiceFailure =
  { reason: "timeout" } | { reason: "unauthenticated" } | { reason: "failed"; detail: string };

export function isRuntimeAuthenticationFailure(error: unknown): boolean {
  return error instanceof RpcTransportError && error.status === 401;
}

export interface RuntimeServiceController {
  refresh(): Promise<void>;
  replace(): Promise<void>;
  recover(): void;
  dispose(): void;
}

const RUNTIME_SERVICE_INSPECTION_TIMEOUT_MS = 10_000;

const RUNTIME_SERVICE_HEALTHY_POLL_MS = 30_000;

const RUNTIME_SERVICE_RETRY_BASE_MS = 1_000;

const RUNTIME_SERVICE_RETRY_CAP_MS = 30_000;

export function createRuntimeServiceController<Capabilities>(
  inspector: RuntimeConnectionInspector<Capabilities>,
  sink: RuntimeServiceSink<Capabilities>,
): RuntimeServiceController {
  type InspectionPresence = "announce" | "quiet";

  let active = true;
  let failures = 0;
  let scheduled: ReturnType<typeof setTimeout> | undefined;
  let attempt: {
    controller: AbortController;
    promise: Promise<void>;
  } | null = null;

  const clearSchedule = () => {
    if (scheduled !== undefined) clearTimeout(scheduled);
    scheduled = undefined;
  };

  const scheduleNext = (kind: "poll" | "retry") => {
    if (!active) return;
    clearSchedule();
    const delay =
      kind === "poll"
        ? RUNTIME_SERVICE_HEALTHY_POLL_MS
        : cappedExponentialBackoffMs(
            Math.max(0, failures - 1),
            RUNTIME_SERVICE_RETRY_BASE_MS,
            RUNTIME_SERVICE_RETRY_CAP_MS,
          );
    scheduled = setTimeout(() => {
      scheduled = undefined;
      if (kind === "poll") failures = 0;
      void inspect("quiet");
    }, delay);
  };

  const runInspection = async (signal: AbortSignal, presence: InspectionPresence) => {
    const timeout = new Error("runtime_service_inspection_timeout");
    let succeeded = false;
    try {
      if (presence === "announce") sink.checking();
      const result = await settleBeforeDeadline(
        signal,
        RUNTIME_SERVICE_INSPECTION_TIMEOUT_MS,
        timeout,
        (current) => inspector.inspect(current),
      );
      if (result === ASYNC_OWNERSHIP_RETIRED || signal.aborted) return;
      sink.replace(result);
      succeeded = true;
    } catch (error) {
      if (signal.aborted) return;
      failures += 1;
      if (error === timeout) sink.unavailable({ reason: "timeout" });
      else if (isRuntimeAuthenticationFailure(error))
        sink.unavailable({ reason: "unauthenticated" });
      else
        sink.unavailable({
          reason: "failed",
          detail: error instanceof Error ? error.message : String(error),
        });
    } finally {
      if (attempt?.controller.signal === signal) {
        attempt = null;
        scheduleNext(succeeded ? "poll" : "retry");
      }
    }
  };

  const inspect = (presence: InspectionPresence): Promise<void> => {
    if (!active) return Promise.resolve();
    if (attempt) return attempt.promise;
    clearSchedule();
    // Checking and the inspector can synchronously trigger refresh or replacement.
    const controller = new AbortController();
    const { promise, resolve } = Promise.withResolvers<void>();
    attempt = { controller, promise };
    resolve(runInspection(controller.signal, presence));
    return promise;
  };

  const retireInspection = () => {
    clearSchedule();
    const predecessor = attempt;
    attempt = null;
    predecessor?.controller.abort();
  };

  return {
    refresh() {
      return inspect("announce");
    },
    replace() {
      if (!active) return Promise.resolve();
      retireInspection();
      failures = 0;
      return inspect("quiet");
    },
    recover() {
      if (!active) return;
      retireInspection();
      failures += 1;
      scheduleNext("retry");
    },
    dispose() {
      if (!active) return;
      active = false;
      retireInspection();
    },
  };
}

export interface RuntimeCapabilityPort {
  useCapability(capability: WireFeature): boolean;
  hasCapability(capability: WireFeature): boolean;
  supportsStreamingMethod(method: string): boolean;
  supportsRuntimeTopic(topic: string): boolean;
}

export type RuntimeServicePhase =
  "checking" | "reconnecting" | "ready" | "degraded" | "unhealthy" | "unavailable";

export interface RuntimeServiceSnapshot {
  phase: RuntimeServicePhase;
  observation: RuntimeServiceObservation | null;
  failure: RuntimeServiceFailure | null;
}

export interface RuntimeServiceStatusPort {
  useSnapshot(): RuntimeServiceSnapshot;
  snapshot(): RuntimeServiceSnapshot;
  refresh(): Promise<void>;
}
