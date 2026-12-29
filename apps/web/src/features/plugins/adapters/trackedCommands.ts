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

export type Send = <T>(command: (signal: AbortSignal) => MutationPromise<T>) => Promise<T>;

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

  /** Whether the whole task was carried out. */
  async run(subject: string, task: (send: Send) => Promise<void>): Promise<boolean> {
    if (this.owner.signal.aborted || isHeld(this.#states.get(subject))) return false;
    this.#publish(subject, { phase: "running" });
    try {
      await task((command) => this.#settle(subject, command));
    } catch (error) {
      this.#publish(subject, { phase: "refused", error });
      return false;
    }
    this.#publish(subject, undefined);
    return !this.owner.signal.aborted;
  }

  /** Forgets a refusal that no longer describes what the person is about to do. */
  forget(subject: string): void {
    if (this.#states.get(subject)?.phase === "refused") this.#publish(subject, undefined);
  }

  async #settle<T>(
    subject: string,
    command: (signal: AbortSignal) => MutationPromise<T>,
  ): Promise<T> {
    const original = this.owner.track(command);
    let attempt: Promise<T> = original;
    for (;;) {
      try {
        const value = await attempt;
        if (attempt !== original) this.#publish(subject, { phase: "running" });
        return value;
      } catch (error) {
        if (this.owner.signal.aborted || !mutationSettlementIsUnknown(error)) throw error;
        const unanswered = { phase: "unanswered", error } as const;
        await new Promise<void>((check) =>
          this.#publish(subject, { ...unanswered, isChecking: false, check }),
        );
        this.#publish(subject, { ...unanswered, isChecking: true, check: () => {} });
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
