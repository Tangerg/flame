import { stringifyJSON } from "@frame/sdk/json";
import {
  isErrorType,
  OperationFailure,
  type Methods,
  type FlameClient,
  type PendingComponentCommand,
  type PluginCommandRecovery,
} from "@flame/runtime-client";

type PendingRead<Command> =
  | { readonly type: "ready"; readonly commands: readonly Command[] }
  | { readonly type: "failed"; readonly error: unknown };

type ObservedCommand = {
  readonly key: string;
  readonly action: "recover" | "retire";
  readonly binding: PluginCommandRecovery["binding"];
};

export type PluginCommandOutcome = ObservedCommand &
  (
    | { readonly type: "confirmed"; readonly output: string }
    | { readonly type: "retired" }
    | { readonly type: "refused" | "unknown"; readonly error: unknown }
  );

type Observation = (ObservedCommand & { readonly type: "checking" }) | PluginCommandOutcome;
type PendingCommand = Pick<PluginCommandRecovery, "idempotencyKey" | "binding">;
type PendingSnapshot = Readonly<{
  read: PendingRead<PendingCommand>;
  observation?: Observation;
  components: PendingRead<PendingComponentCommand>;
}>;

export class PendingPluginCommands {
  #snapshot?: PendingSnapshot;
  readonly #listeners = new Set<() => void>();

  constructor(
    private readonly signal: AbortSignal,
    private readonly journal: Pick<Methods["plugins"], "commands" | "subscribeCommands">,
    private readonly components: FlameClient["componentCommands"],
    private readonly track: <P extends Promise<unknown>>(
      operation: (signal: AbortSignal) => P,
    ) => P,
  ) {
    if (signal.aborted) return;
    const stop = journal.subscribeCommands(this.refresh);
    signal.addEventListener("abort", stop, { once: true });
    signal.addEventListener("abort", components.subscribe(this.refresh), { once: true });
    this.refresh();
  }

  snapshot = (): PendingSnapshot | undefined => this.#snapshot;

  subscribe = (listener: () => void): (() => void) => {
    this.#listeners.add(listener);
    return () => this.#listeners.delete(listener);
  };

  refresh = (): void => {
    if (!this.signal.aborted) this.#publish(this.#read(), this.#snapshot?.observation);
  };

  /** Forgets the last answer once it has been read. */
  dismiss = (): void => {
    if (!this.signal.aborted && this.#snapshot?.observation?.type !== "checking") {
      this.#publish(this.#read());
    }
  };

  async observe(key: string, action: "recover" | "retire"): Promise<void> {
    if (this.signal.aborted || this.#snapshot?.observation?.type === "checking") return;
    // Another plugin view can settle the original after this panel lists it.
    const read = this.#read();
    const original =
      read.type === "ready"
        ? read.commands.find((command) => command.idempotencyKey === key)
        : undefined;
    if (!original) {
      this.#publish(read, this.#snapshot?.observation);
      return;
    }
    const command = { key, action, binding: original.binding };
    this.#publish(read, { type: "checking", ...command });
    let outcome: PluginCommandOutcome;
    try {
      if (action === "retire") {
        await this.track((signal) => original.retire(signal));
        outcome = { type: "retired", ...command };
      } else {
        const output = await this.track((signal) => original.recover(stringifyJSON, signal));
        outcome = { type: "confirmed", ...command, output };
      }
    } catch (error) {
      outcome = isErrorType(error, "command_retired")
        ? { type: "retired", ...command }
        : { type: error instanceof OperationFailure ? "refused" : "unknown", ...command, error };
    }
    if (!this.signal.aborted) this.#publish(this.#read(), outcome);
  }

  #read(): PendingRead<PluginCommandRecovery> {
    try {
      return {
        type: "ready",
        commands: this.journal.commands().filter((command) => command.state === "recoverable"),
      };
    } catch (error) {
      return { type: "failed", error };
    }
  }

  check(command: PendingComponentCommand) {
    return this.track((signal) => command.check(signal));
  }
  #componentCommands(): PendingRead<PendingComponentCommand> {
    try {
      return { type: "ready", commands: this.components.pending() };
    } catch (error) {
      return { type: "failed", error };
    }
  }

  #publish(read: PendingRead<PluginCommandRecovery>, observation?: Observation): void {
    this.#snapshot = {
      components: this.#componentCommands(),
      read:
        read.type === "ready"
          ? {
              type: "ready",
              commands: read.commands.map(({ idempotencyKey, binding }) => ({
                idempotencyKey,
                binding,
              })),
            }
          : read,
      observation,
    };
    for (const listener of this.#listeners) {
      listener();
    }
  }
}
