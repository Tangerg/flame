import type { WorkspaceComponentContext } from "@flame/component-sdk";
import {
  type FlameClient,
  type MutationPromise,
  mutationSettlementIsUnknown,
  type TaskTree,
} from "@flame/runtime-client";

type TaskWorktrees = FlameClient["tasks"];
type OpenMutation = (signal: AbortSignal) => MutationPromise<TaskTree>;
export type TaskWorktreeMutation = "create" | "apply" | "release";

export type CommandStatus =
  | { phase: "idle" }
  | { phase: "sending"; operation: TaskWorktreeMutation }
  | {
      phase: "unconfirmed";
      operation: TaskWorktreeMutation;
      error?: unknown;
      retry: OpenMutation;
      checking?: boolean;
    }
  | { phase: "failed"; operation?: TaskWorktreeMutation; error: unknown };

export class NoGitCheckout extends Error {}

export class TaskWorktreeCommands {
  #state: CommandStatus = { phase: "idle" };
  readonly #listeners = new Set<() => void>();

  constructor(
    private readonly context: Pick<
      WorkspaceComponentContext<"repositories" | "tasks">,
      "runtime" | "track" | "signal"
    >,
  ) {}

  readonly snapshot = (): CommandStatus => this.#state;

  readonly subscribe = (listener: () => void): (() => void) => {
    this.#listeners.add(listener);
    return () => this.#listeners.delete(listener);
  };

  /** A refusal stops speaking once its reader has moved on. */
  dismiss(): void {
    if (this.#state.phase === "failed") this.#publish({ phase: "idle" });
  }

  restorePending(): boolean {
    if (
      this.context.signal.aborted ||
      this.#state.phase === "sending" ||
      this.#state.phase === "unconfirmed"
    ) {
      return false;
    }
    try {
      const [pending] = this.context.runtime.tasks.pendingCommands();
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

  async create({
    source,
    base,
    setup,
  }: {
    source: { workspaceId: string } | { path: string };
    base: string;
    setup?: string;
  }): Promise<TaskTree | undefined> {
    if (!this.restorePending()) return undefined;
    const { runtime } = this.context;
    this.#publish({ phase: "sending", operation: "create" });
    try {
      const sourceId =
        "workspaceId" in source
          ? source.workspaceId
          : (
              await this.context.track((signal) =>
                runtime.workspaces.resolve(
                  { kind: "hostPath", path: source.path },
                  signal,
                ),
              )
            ).id;
      const checkout = await this.context.track((signal) =>
        runtime.workspaces.checkout({ workspaceId: sourceId }, signal),
      );
      if (!checkout) throw new NoGitCheckout();
      return this.#observe("create", (signal) =>
        runtime.tasks.create(
          { sourceId, revision: checkout.revision, base, setup },
          signal,
        ),
      );
    } catch (error) {
      if (!this.context.signal.aborted) {
        this.#publish({ phase: "failed", operation: "create", error });
      }
      return undefined;
    }
  }

  apply(
    request: Parameters<TaskWorktrees["handoff"]>[0],
  ): Promise<TaskTree | undefined> {
    return this.#submit("apply", (signal) =>
      this.context.runtime.tasks.handoff(request, signal),
    );
  }

  release(
    request: Parameters<TaskWorktrees["release"]>[0],
  ): Promise<TaskTree | undefined> {
    return this.#submit("release", (signal) =>
      this.context.runtime.tasks.release(request, signal),
    );
  }

  async recover(): Promise<TaskTree | undefined> {
    const state = this.#state;
    if (state.phase !== "unconfirmed" || state.checking) return undefined;
    const task = await this.#observe(state.operation, state.retry, state.retry);
    this.restorePending();
    return task;
  }

  #submit(
    operation: TaskWorktreeMutation,
    open: OpenMutation,
  ): Promise<TaskTree | undefined> {
    if (!this.restorePending()) return Promise.resolve(undefined);
    return this.#observe(operation, open);
  }

  async #observe(
    operation: TaskWorktreeMutation,
    open: OpenMutation,
    retry?: OpenMutation,
  ): Promise<TaskTree | undefined> {
    if (this.context.signal.aborted) return undefined;
    this.#publish(
      retry
        ? { phase: "unconfirmed", operation, retry, checking: true }
        : { phase: "sending", operation },
    );
    let original: MutationPromise<TaskTree> | undefined;
    let task: TaskTree;
    try {
      task = await this.context.track((signal) => (original = open(signal)));
    } catch (error) {
      if (this.context.signal.aborted) return undefined;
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
        this.#publish({ phase: "failed", operation, error });
      }
      return undefined;
    }
    if (this.context.signal.aborted) return undefined;
    this.#publish({ phase: "idle" });
    return task;
  }

  #publish(state: CommandStatus): void {
    this.#state = state;
    for (const listener of this.#listeners) {
      listener();
    }
  }
}
