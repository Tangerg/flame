import { isErrorType, type FlameClient } from "@flame/runtime-client";
import { lineWentDown } from "@/features/agent/application/acrossConnections";
import { type RunAddress, type RunStops } from "@/features/agent/application/run/runStops";
import { type RuntimeStream } from "@/features/connection/public/services";

// The Run ended or was stopped just before, or it left with its Session or its history.
const NOTHING_TO_STOP = ["run_finished", "run_stopping", "not_found", "history_changed"] as const;

export class RuntimeRunStops implements RunStops {
  constructor(
    private readonly runtimeClient: () => FlameClient,
    private readonly stream: Pick<RuntimeStream, "connectionGeneration" | "reportConnectionLoss">,
    private readonly onRefused: (sessionId: string, error: unknown) => void,
  ) {}

  // The Runtime carries an accepted stop out until its Run has ended, so only a refusal ends one.
  readonly #requested = new Set<string>();
  readonly #unanswered = new Map<string, RunAddress>();
  readonly #listeners = new Set<() => void>();
  #connection = new AbortController();

  request(run: RunAddress): boolean {
    if (this.#requested.has(run.runId)) return false;
    this.#requested.add(run.runId);
    this.#unanswered.set(run.runId, run);
    this.#notify();
    void this.#ask(run);
    return true;
  }

  isRequested(runId: string): boolean {
    return this.#requested.has(runId);
  }

  readonly subscribe = (listener: () => void) => {
    this.#listeners.add(listener);
    return () => this.#listeners.delete(listener);
  };

  /** Asks a new connection for what the last one left open. */
  resume(): void {
    this.#connection.abort();
    this.#connection = new AbortController();
    for (const run of this.#unanswered.values()) void this.#ask(run);
  }

  /** Another store has none of these Runs. */
  forget(): void {
    this.#connection.abort();
    this.#connection = new AbortController();
    this.#requested.clear();
    this.#unanswered.clear();
    this.#notify();
  }

  dispose(): void {
    this.#connection.abort();
  }

  async #ask(run: RunAddress): Promise<void> {
    const generation = this.stream.connectionGeneration();
    if (!generation) return;
    const { signal } = this.#connection;
    const client = this.runtimeClient();
    try {
      // Another Runtime process does not know the conditions of the last one.
      const { condition } = (await client.runs.get(run, signal)).run.actions.cancel;
      if (condition) await client.runs.cancel({ ...run, condition: condition.token });
      this.#unanswered.delete(run.runId);
    } catch (error) {
      if (signal.aborted) return;
      if (lineWentDown(error)) {
        this.stream.reportConnectionLoss(generation);
        return;
      }
      this.#unanswered.delete(run.runId);
      this.#requested.delete(run.runId);
      this.#notify();
      if (!NOTHING_TO_STOP.some((type) => isErrorType(error, type)))
        this.onRefused(run.sessionId, error);
    }
  }

  #notify(): void {
    for (const listener of this.#listeners) listener();
  }
}
