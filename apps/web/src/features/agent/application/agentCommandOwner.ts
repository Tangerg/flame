import { GenerationRetiredError } from "@/lib/asyncOwnership";
import { createPublicationSlot } from "@/lib/publicationSlot";
import { RetirableTaskCohort } from "@/lib/taskQueue";
import { tupleKey } from "@/lib/tupleKey";

const AGENT_COMMAND_OWNER = "agent_command_owner";
interface SessionRollbackLease {
  isCurrent(): boolean;
  release(): void;
}

interface AgentCommandEffect {
  settle(): void;
  rollback(): void;
}

export function createAgentCommands() {
  const editObservers = new Set<() => void>();
  function notifyEdits() {
    for (const observe of editObservers) observe();
  }

  class AgentCommandOwner {
    readonly #creates = new Map<string, Promise<unknown>>();
    readonly #forks = new Map<string, Promise<unknown>>();
    readonly #rollbackSessions = new Set<string>();
    readonly #effects = new Set<AgentCommandEffect>();
    readonly #steerRetries = new Map<string, () => void>();
    readonly #retiredError = new GenerationRetiredError(AGENT_COMMAND_OWNER);
    readonly #cohort = new RetirableTaskCohort(this.#retiredError);

    private constructor() {}

    static install(): AgentCommandOwner {
      const owner = new AgentCommandOwner();
      agentCommandPublication.publish(owner, (predecessor) => predecessor.#retire());
      return owner;
    }

    static current(): AgentCommandOwner {
      const owner = agentCommandPublication.current();
      if (!owner) throw new GenerationRetiredError(AGENT_COMMAND_OWNER);
      return owner;
    }

    isCurrent(): boolean {
      return !this.#cohort.retired && agentCommandPublication.owns(this);
    }

    assertCurrent(): void {
      if (!agentCommandPublication.owns(this)) throw this.#retiredError;
      this.#cohort.assertCurrent();
    }

    run<T>(start: () => T | PromiseLike<T>): Promise<T> {
      return this.#cohort.run(start);
    }

    runSessionCreate<T>(key: string | null, execute: () => Promise<T>): Promise<T> {
      this.assertCurrent();
      if (key === null) return this.#cohort.run(execute);
      return this.#runSingleFlight(this.#creates, key, execute);
    }

    runSessionFork<T>(key: string, execute: () => Promise<T>): Promise<T> {
      this.assertCurrent();
      return this.#runSingleFlight(this.#forks, key, execute);
    }

    beginSessionRollback(sessionId: string): SessionRollbackLease | null {
      this.assertCurrent();
      if (this.#rollbackSessions.has(sessionId)) return null;
      this.#rollbackSessions.add(sessionId);
      let released = false;
      return {
        isCurrent: () => this.isCurrent(),
        release: () => {
          if (released) return;
          released = true;
          this.#rollbackSessions.delete(sessionId);
        },
      };
    }

    serializeSessionEdit<T>(sessionId: string, execute: () => Promise<T>): Promise<T> {
      this.assertCurrent();
      const edit = this.#cohort.runSerial(tupleKey("session-edit", sessionId), execute);
      notifyEdits();
      return edit.finally(notifyEdits);
    }

    isEditingSession(sessionId: string): boolean {
      return this.#cohort.hasSerialWork(tupleKey("session-edit", sessionId));
    }

    serializeApprovalMode<T>(execute: () => Promise<T>): Promise<T> {
      this.assertCurrent();
      return this.#cohort.runSerial("approval-mode", execute);
    }

    serializeApprovalRules<T>(execute: () => Promise<T>): Promise<T> {
      this.assertCurrent();
      return this.#cohort.runSerial("approval-rules", execute);
    }

    trackEffect(rollback: () => void): AgentCommandEffect {
      this.assertCurrent();
      let pending = true;
      const effect: AgentCommandEffect = {
        settle: () => {
          if (!pending) return;
          pending = false;
          this.#effects.delete(effect);
        },
        rollback: () => {
          if (!pending) return;
          pending = false;
          this.#effects.delete(effect);
          rollback();
        },
      };
      this.#effects.add(effect);
      return effect;
    }

    retainSteerRetry(messageId: string, retry: () => void): void {
      this.assertCurrent();
      this.#steerRetries.set(messageId, retry);
    }

    retrySteer(messageId: string): boolean {
      this.assertCurrent();
      const retry = this.#steerRetries.get(messageId);
      if (!retry) return false;
      this.#steerRetries.delete(messageId);
      retry();
      return true;
    }

    dispose(): void {
      if (this.#cohort.retired) return;
      agentCommandPublication.withdraw(this);
      this.#retire();
    }

    #runSingleFlight<T>(
      flights: Map<string, Promise<unknown>>,
      key: string,
      execute: () => Promise<T>,
    ): Promise<T> {
      const existing = flights.get(key) as Promise<T> | undefined;
      if (existing) return existing;
      const operation = this.#cohort.run(execute);
      const tracked = operation.finally(() => {
        if (flights.get(key) === tracked) flights.delete(key);
      });
      flights.set(key, tracked);
      return tracked;
    }

    #retire(): void {
      if (this.#cohort.retired) return;
      this.#cohort.retire();
      notifyEdits();
      this.#creates.clear();
      this.#forks.clear();
      this.#rollbackSessions.clear();
      this.#steerRetries.clear();
      for (const effect of [...this.#effects]) effect.rollback();
    }
  }

  const agentCommandPublication = createPublicationSlot<AgentCommandOwner>();

  function agentCommandOwner(): AgentCommandOwner {
    return AgentCommandOwner.current();
  }

  return {
    replace: AgentCommandOwner.install,
    current: agentCommandOwner,
    isEditing(sessionId: string) {
      return agentCommandPublication.current()?.isEditingSession(sessionId) ?? false;
    },
    subscribeEdits(observe: () => void) {
      editObservers.add(observe);
      return () => editObservers.delete(observe);
    },
    dispose() {
      agentCommandPublication.current()?.dispose();
    },
  };
}
export type AgentCommands = ReturnType<typeof createAgentCommands>;
export type AgentCommandOwner = ReturnType<AgentCommands["current"]>;
