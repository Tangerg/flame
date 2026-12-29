import type { AgentInputSettlement } from "./input/inputSubmission";
import type { RunAdmission } from "@flame/runtime-client";
import type { DraftPart } from "@/features/agent/public/contentBlock";
import { GenerationRetiredError } from "@/lib/asyncOwnership";
import { createPublicationSlot } from "@/lib/publicationSlot";
import { RetirableTaskCohort } from "@/lib/taskQueue";
import { tupleKey } from "@/lib/tupleKey";

const AGENT_COMMAND_OWNER = "agent_command_owner";
/** A history on its way back to before a Run. */
export interface HistoryRewrite {
  readonly runId: string;
  /** Its message goes out again, with what it says now if that has changed. */
  readonly resending: { readonly input?: readonly DraftPart[] } | null;
}

interface SessionRollbackLease {
  isCurrent(): boolean;
  /** The message of the Run sent again now stands in the rewritten history. */
  resent(): void;
  release(): void;
}

interface UnansweredSteer {
  readonly sentHere: boolean;
  retry(): Promise<AgentInputSettlement>;
  settle(admission: RunAdmission): void;
}

interface AgentCommandEffect {
  settle(): void;
  rollback(): void;
}

export function createAgentCommands() {
  const observers = new Set<() => void>();
  function notify() {
    for (const observe of observers) {
      observe();
    }
  }

  class AgentCommandOwner {
    readonly #forks = new Map<string, { sessionId: string; flight: Promise<unknown> }>();
    readonly #rollbacks = new Map<string, { rewrite: HistoryRewrite | null }>();
    readonly #effects = new Set<AgentCommandEffect>();
    readonly #steers = new Map<string, UnansweredSteer>();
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

    run<T>(start: (signal: AbortSignal) => T | PromiseLike<T>): Promise<T> {
      return this.#cohort.run(start);
    }

    runSessionFork<T>(
      sessionId: string,
      key: string,
      execute: (signal: AbortSignal) => Promise<T>,
    ): Promise<T> {
      this.assertCurrent();
      const existing = this.#forks.get(key);
      if (existing) return existing.flight as Promise<T>;
      const flight = this.#cohort.run(execute).finally(() => {
        if (this.#forks.get(key)?.flight === flight) this.#forks.delete(key);
        notify();
      });
      this.#forks.set(key, { sessionId, flight });
      notify();
      return flight;
    }

    beginSessionRollback(
      sessionId: string,
      rewrite: HistoryRewrite | null,
    ): SessionRollbackLease | null {
      this.assertCurrent();
      if (this.#rollbacks.has(sessionId)) return null;
      const rollback = { rewrite };
      this.#rollbacks.set(sessionId, rollback);
      notify();
      return {
        isCurrent: () => this.isCurrent(),
        resent: () => {
          rollback.rewrite = null;
          notify();
        },
        release: () => {
          if (this.#rollbacks.get(sessionId) !== rollback) return;
          this.#rollbacks.delete(sessionId);
          notify();
        },
      };
    }

    isChangingHistory(sessionId: string): boolean {
      return (
        this.#rollbacks.has(sessionId) ||
        this.#forks.values().some((fork) => fork.sessionId === sessionId)
      );
    }

    historyRewrite(sessionId: string): HistoryRewrite | null {
      return this.#rollbacks.get(sessionId)?.rewrite ?? null;
    }

    serializeSessionEdit<T>(sessionId: string, execute: () => Promise<T>): Promise<T> {
      this.assertCurrent();
      const edit = this.#cohort.runSerial(tupleKey("session-edit", sessionId), execute);
      notify();
      return edit.finally(notify);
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

    retainSteer(messageId: string, steer: UnansweredSteer): void {
      this.assertCurrent();
      this.#steers.set(messageId, steer);
    }

    #takeSteer(messageId: string): UnansweredSteer | undefined {
      this.assertCurrent();
      const steer = this.#steers.get(messageId);
      this.#steers.delete(messageId);
      return steer;
    }

    /** Sends again what left from this window. What an earlier one left waits for a word. */
    resumeSteers(): void {
      for (const [messageId, { sentHere }] of [...this.#steers]) {
        if (sentHere) this.retrySteer(messageId);
      }
    }

    retrySteer(messageId: string): Promise<AgentInputSettlement> | undefined {
      return this.#takeSteer(messageId)?.retry();
    }

    settleSteer(messageId: string, admission: RunAdmission): boolean {
      const steer = this.#takeSteer(messageId);
      steer?.settle(admission);
      return steer !== undefined;
    }

    dispose(): void {
      if (this.#cohort.retired) return;
      agentCommandPublication.withdraw(this);
      this.#retire();
    }

    #retire(): void {
      if (this.#cohort.retired) return;
      this.#cohort.retire();
      this.#forks.clear();
      this.#rollbacks.clear();
      notify();
      this.#steers.clear();
      for (const effect of [...this.#effects]) {
        effect.rollback();
      }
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
    isChangingHistory(sessionId: string) {
      return agentCommandPublication.current()?.isChangingHistory(sessionId) ?? false;
    },
    historyRewrite(sessionId: string) {
      return agentCommandPublication.current()?.historyRewrite(sessionId) ?? null;
    },
    subscribe(observe: () => void) {
      observers.add(observe);
      return () => observers.delete(observe);
    },
    dispose() {
      agentCommandPublication.current()?.dispose();
    },
  };
}
export type AgentCommands = ReturnType<typeof createAgentCommands>;
export type AgentCommandOwner = ReturnType<AgentCommands["current"]>;
