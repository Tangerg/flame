import { settleBeforeAbort } from "@/lib/asyncOwnership";
import { mutationSettlementIsUnknown, type MutationPromise } from "@flame/runtime-client";

/** What became of the last task about one subject. Nothing is kept of a task that worked. */
export type CommandState =
  | { readonly phase: "running" }
  | { readonly phase: "refused"; readonly error: unknown }
  | {
      readonly phase: "unanswered";
      readonly error: unknown;
      readonly isChecking: boolean;
      /** Asks for the outcome of the original command. The task goes on from there. */
      check(): void;
    };

/** A subject takes one task at a time. */
export const isHeld = (state: CommandState | undefined) =>
  state !== undefined && state.phase !== "refused";

export type Send = <Request, Result>(
  command: (request: Request, signal: AbortSignal) => MutationPromise<Result>,
  request: Request,
) => Promise<Result>;

interface CommandOwner {
  readonly signal: AbortSignal;
  track<P extends Promise<unknown>>(operation: (signal: AbortSignal) => P): P;
}

/** One task at a time for each subject. One that nobody answered waits until somebody does. */
export class TrackedCommands {
  #states: ReadonlyMap<string, CommandState> = new Map();
  readonly #listeners = new Set<() => void>();

  constructor(private readonly owner: CommandOwner) {}

  readonly snapshot = (): ReadonlyMap<string, CommandState> => this.#states;

  readonly subscribe = (listener: () => void): (() => void) => {
    this.#listeners.add(listener);
    return () => this.#listeners.delete(listener);
  };

  /** Only the task that completed for this owner can continue from its answer. */
  async run<T>(subject: string, task: (send: Send) => Promise<T>): Promise<T | undefined> {
    if (this.owner.signal.aborted || isHeld(this.#states.get(subject))) return;
    this.#publish(subject, { phase: "running" });
    let result: T;
    try {
      result = await task((command, request) => {
        const original = this.owner.track((signal) => command(request, signal));
        return this.#settle(subject, original);
      });
    } catch (error) {
      this.#publish(subject, { phase: "refused", error });
      return;
    }
    this.#publish(subject, undefined);
    if (!this.owner.signal.aborted) return result;
  }

  /** Forgets a refusal that no longer describes what the person is about to do. */
  forget(subject: string): void {
    if (this.#states.get(subject)?.phase === "refused") this.#publish(subject, undefined);
  }

  async #settle<T>(subject: string, original: MutationPromise<T>): Promise<T> {
    let attempt: Promise<T> = original;
    for (;;) {
      try {
        const value = await attempt;
        if (attempt !== original) this.#publish(subject, { phase: "running" });
        return value;
      } catch (error) {
        if (this.owner.signal.aborted || !mutationSettlementIsUnknown(error)) throw error;
        const resume = Promise.withResolvers<void>();
        const unanswered = { phase: "unanswered", error, check: resume.resolve } as const;
        this.#publish(subject, { ...unanswered, isChecking: false });
        await settleBeforeAbort(resume.promise, this.owner.signal);
        this.owner.signal.throwIfAborted();
        this.#publish(subject, { ...unanswered, isChecking: true });
        attempt = this.owner.track((signal) => original.retry({ signal }));
      }
    }
  }

  #publish(subject: string, state: CommandState | undefined): void {
    if (this.owner.signal.aborted) return;
    const states = new Map(this.#states);
    if (state) {
      states.set(subject, state);
    } else {
      states.delete(subject);
    }
    this.#states = states;
    for (const listener of this.#listeners) {
      listener();
    }
  }
}
