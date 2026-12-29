import {
  isErrorType,
  RunHistoryRemovedError,
  type Cancellation,
  type CancelRunRequest,
  type FlameClient,
  type MutationPromise,
} from "@flame/runtime-client";
import { lineWentDown } from "@/features/agent/application/acrossConnections";
import type { RunStops } from "@/features/agent/application/run/runStops";
import type { AgentSessionViewPort } from "@/features/agent/application/session/sessionAccess";
import type { RuntimeStream } from "@/features/connection/public/services";

// The Run ended or was stopped just before, or it left with its Session or its history.
const NOTHING_TO_STOP = ["run_finished", "run_stopping", "not_found", "history_changed"] as const;

interface Stop {
  readonly target: CancelRunRequest;
  delivery:
    | "queued"
    | "accepted"
    | {
        client: FlameClient;
        namespace: string;
        command: MutationPromise<Cancellation>;
      };
}

export class RuntimeRunStops implements RunStops {
  readonly #pending = new Map<string, Stop>();
  readonly #listeners = new Set<() => void>();
  readonly #unsubscribe: () => void;
  #connection = new AbortController();

  constructor(
    private readonly runtimeClient: () => FlameClient,
    private readonly stream: Pick<RuntimeStream, "connectionGeneration" | "reportConnectionLoss">,
    private readonly view: Pick<AgentSessionViewPort, "getSession" | "subscribeSessions">,
    private readonly onRefused: (sessionId: string, error: unknown) => void,
  ) {
    this.#unsubscribe = view.subscribeSessions(() => this.#releaseObserved());
  }

  request(target: CancelRunRequest): boolean {
    if (this.#pending.has(target.runId)) return false;
    const stop: Stop = { target, delivery: "queued" };
    this.#pending.set(target.runId, stop);
    void this.#ask(stop);
    this.#notify();
    return true;
  }

  isRequested(runId: string): boolean {
    return this.#pending.has(runId);
  }

  readonly subscribe = (listener: () => void) => {
    this.#listeners.add(listener);
    return () => this.#listeners.delete(listener);
  };

  resume(): void {
    this.#connection.abort();
    this.#connection = new AbortController();
    for (const stop of this.#pending.values()) {
      void this.#ask(stop);
    }
  }

  forget(): void {
    this.#connection.abort();
    this.#connection = new AbortController();
    this.#pending.clear();
    this.#notify();
  }

  dispose(): void {
    this.#connection.abort();
    this.#unsubscribe();
  }

  async #ask(stop: Stop): Promise<void> {
    const generation = this.stream.connectionGeneration();
    const { target, delivery } = stop;
    if (!generation || delivery === "accepted") return;
    const { signal } = this.#connection;
    try {
      const client = this.runtimeClient();
      const namespace =
        delivery === "queued" ? generation.process.storeNamespace : delivery.namespace;
      let command: MutationPromise<Cancellation>;
      if (delivery === "queued") {
        command = client.runs.cancel(target, signal);
      } else if (delivery.client === client) {
        command = delivery.command.retry({ signal });
      } else {
        const identity = { idempotencyKey: delivery.command.idempotencyKey, namespace };
        command = client.runtime.retryCommand("runs.cancel", identity, target, signal);
      }
      stop.delivery = { client, namespace, command };
      await command;
    } catch (error) {
      if (signal.aborted) return;
      if (lineWentDown(error)) {
        this.stream.reportConnectionLoss(generation);
        return;
      }
      this.#pending.delete(target.runId);
      this.#notify();
      if (error instanceof RunHistoryRemovedError) return;
      if (!NOTHING_TO_STOP.some((type) => isErrorType(error, type))) {
        this.onRefused(target.sessionId, error);
      }
      return;
    }
    if (signal.aborted) return;
    stop.delivery = "accepted";
    this.#releaseObserved();
  }

  // Either the receipt or the watch can arrive first. Keep the original command
  // until confirmed and the Stop button held until the view catches up.
  #releaseObserved(): void {
    let changed = false;
    for (const [id, { target, delivery }] of this.#pending) {
      if (delivery !== "accepted") continue;
      const view = this.view.getSession(target.sessionId)?.view;
      const run = view?.runsById.get(id);
      if (
        view?.session?.historyId === target.historyId &&
        run &&
        !run.stopping &&
        run.status !== "finished"
      ) {
        continue;
      }
      this.#pending.delete(id);
      changed = true;
    }
    if (changed) this.#notify();
  }

  #notify(): void {
    for (const listener of this.#listeners) {
      listener();
    }
  }
}
