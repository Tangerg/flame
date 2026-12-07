import type { ComponentContext } from "@flame/component-sdk";
import {
  type FlameClient,
  type MutationPromise,
  mutationSettlementIsUnknown,
} from "@flame/runtime-client";

type TaskWorktrees = FlameClient["workspaces"]["tasks"];
type OpenMutation = (signal: AbortSignal) => MutationPromise<unknown>;
export type TaskWorktreeMutation = "create" | "apply" | "release";

type CommandStatus =
  | { phase: "idle" }
  | { phase: "sending" | "committed"; operation: TaskWorktreeMutation }
  | {
      phase: "unconfirmed";
      operation: TaskWorktreeMutation;
      error?: unknown;
      retry: OpenMutation;
    }
  | { phase: "failed"; error: unknown };

export class TaskWorktreeCommands {
  #state: CommandStatus = { phase: "idle" };
  readonly #listeners = new Set<() => void>();

  constructor(
    private readonly context: Pick<
      ComponentContext,
      "runtime" | "track" | "signal"
    >,
  ) {}

  readonly snapshot = (): CommandStatus => this.#state;

  readonly subscribe = (listener: () => void): (() => void) => {
    this.#listeners.add(listener);
    return () => this.#listeners.delete(listener);
  };

  clearFailure(): void {
    if (this.#state.phase === "failed") this.#publish({ phase: "idle" });
  }

  restorePending(): boolean {
    if (
      this.context.signal.aborted ||
      this.#state.phase === "sending" ||
      this.#state.phase === "unconfirmed"
    )
      return false;
    try {
      const [pending] = this.context.runtime.workspaces.tasks.pendingCommands();
      if (!pending) return true;
      this.#publish({
        phase: "unconfirmed",
        operation: pending.operation,
        retry: pending.retry,
      });
    } catch (error) {
      this.#publish({ phase: "failed", error });
    }
    return false;
  }

  create(request: Parameters<TaskWorktrees["create"]>[0]): Promise<boolean> {
    return this.#submit("create", (signal) =>
      this.context.runtime.workspaces.tasks.create(request, signal),
    );
  }

  apply(request: Parameters<TaskWorktrees["apply"]>[0]): Promise<boolean> {
    return this.#submit("apply", (signal) =>
      this.context.runtime.workspaces.tasks.apply(request, signal),
    );
  }

  release(id: string): Promise<boolean> {
    return this.#submit("release", (signal) =>
      this.context.runtime.workspaces.tasks.release(id, signal),
    );
  }

  async recover(): Promise<boolean> {
    const state = this.#state;
    if (state.phase !== "unconfirmed") return false;
    const accepted = await this.#observe(
      state.operation,
      state.retry,
      state.retry,
    );
    this.restorePending();
    return accepted;
  }

  #submit(operation: TaskWorktreeMutation, open: OpenMutation): Promise<boolean> {
    if (!this.restorePending()) return Promise.resolve(false);
    return this.#observe(operation, open);
  }

  async #observe(
    operation: TaskWorktreeMutation,
    open: OpenMutation,
    retry?: OpenMutation,
  ): Promise<boolean> {
    if (this.context.signal.aborted) return false;
    this.#publish({ phase: "sending", operation });
    let original: MutationPromise<unknown> | undefined;
    try {
      await this.context.track((signal) => (original = open(signal)));
    } catch (error) {
      if (this.context.signal.aborted) return false;
      if (original && mutationSettlementIsUnknown(error)) {
        const receipt = original;
        this.#publish({
          phase: "unconfirmed",
          operation,
          error,
          retry: (signal) => receipt.retry({ signal }),
        });
      } else if (!original && retry) {
        this.#publish({ phase: "unconfirmed", operation, error, retry });
      } else {
        this.#publish({ phase: "failed", error });
      }
      return false;
    }
    if (this.context.signal.aborted) return false;
    this.#publish({ phase: "committed", operation });
    return true;
  }

  #publish(state: CommandStatus): void {
    this.#state = state;
    for (const listener of this.#listeners) listener();
  }
}
