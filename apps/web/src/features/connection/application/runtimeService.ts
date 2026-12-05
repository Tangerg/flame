import { RpcTransportError, type WireFeature } from "@flame/runtime-client";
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
  start(): void;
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
  let active = true;
  let monitoring = false;
  let failures = 0;
  let scheduled: ReturnType<typeof setTimeout> | undefined;
  let attempt: {
    controller: AbortController;
    promise: Promise<void>;
    releaseDeadline: () => void;
  } | null = null;

  const clearSchedule = () => {
    if (scheduled !== undefined) clearTimeout(scheduled);
    scheduled = undefined;
  };

  const scheduleNext = (kind: "poll" | "retry") => {
    if (!active || !monitoring) return;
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

  const inspect = (presence: "announce" | "quiet"): Promise<void> => {
    if (!active) return Promise.resolve();
    if (attempt) return attempt.promise;
    clearSchedule();

    const controller = new AbortController();
    const timeoutError = new Error("runtime_service_inspection_timeout");
    let deadlineSettled = false;
    let resolveDeadline!: () => void;
    let timeout: ReturnType<typeof setTimeout> | undefined;
    const deadline = new Promise<never>((resolve, reject) => {
      resolveDeadline = () => resolve(undefined as never);
      timeout = setTimeout(() => {
        timeout = undefined;
        deadlineSettled = true;
        reject(timeoutError);
        controller.abort();
      }, RUNTIME_SERVICE_INSPECTION_TIMEOUT_MS);
    });
    const releaseDeadline = () => {
      if (timeout !== undefined) clearTimeout(timeout);
      timeout = undefined;
      if (deadlineSettled) return;
      deadlineSettled = true;
      resolveDeadline();
    };
    if (presence === "announce") sink.checking();
    let inspection: Promise<RuntimeConnectionInspection<Capabilities>>;
    try {
      inspection = inspector.inspect(controller.signal);
    } catch (error) {
      inspection = Promise.reject(error);
    }
    let succeeded = false;
    const promise = Promise.race([inspection, deadline])
      .then((result) => {
        if (!active || controller.signal.aborted) return;
        succeeded = true;
        sink.replace(result);
      })
      .catch((error: unknown) => {
        if (!active) return;
        if (error === timeoutError) {
          failures += 1;
          sink.unavailable({ reason: "timeout" });
          return;
        }
        if (controller.signal.aborted) return;
        failures += 1;
        sink.unavailable(
          isRuntimeAuthenticationFailure(error)
            ? { reason: "unauthenticated" }
            : { reason: "failed", detail: error instanceof Error ? error.message : String(error) },
        );
      })
      .finally(() => {
        releaseDeadline();
        const ownsAttempt = attempt?.controller === controller;
        if (ownsAttempt) attempt = null;
        if (!active || !monitoring || !ownsAttempt) return;
        scheduleNext(succeeded ? "poll" : "retry");
      });
    attempt = { controller, promise, releaseDeadline };
    return promise;
  };

  const retireInspection = () => {
    clearSchedule();
    const predecessor = attempt;
    attempt = null;
    predecessor?.controller.abort();
    predecessor?.releaseDeadline();
  };

  return {
    start() {
      if (!active || monitoring) return;
      monitoring = true;
      void inspect("announce");
    },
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
      monitoring = false;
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
