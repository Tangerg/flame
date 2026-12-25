import type { Answer, Request } from "@flame/runtime-client/wire";
import type { AgentSessionViewPort } from "@/features/agent/application/session/sessionAccess";
import type { AnswerContent } from "@/features/agent/domain/hitl";

type SubmissionState = "unsubmitted" | "pending" | "accepted";
interface Batch {
  condition: string;
  answers: Map<string, Answer>;
  submitted: boolean;
}

export class AnswerDrafts {
  readonly #batches = new Map<string, Batch>();
  readonly #listeners = new Set<() => void>();
  readonly #unsubscribe: () => void;
  #retired = false;
  constructor(private readonly view: AgentSessionViewPort) {
    this.#unsubscribe = view.subscribeSessions((sessions) => {
      let changed = false;
      for (const [sessionId, batch] of this.#batches) {
        if (sessions[sessionId]?.view.openSet?.condition !== batch.condition) {
          this.#batches.delete(sessionId);
          changed = true;
        }
      }
      if (changed) this.#changed();
    });
  }

  stage(request: Request, content: AnswerContent): boolean {
    const { sessionId, id } = request;
    const entry = this.view.getSession(sessionId);
    const set = entry?.view.openSet;
    if (
      this.#retired ||
      !entry?.actions ||
      !set?.condition ||
      set.condition !== request.answer.condition ||
      !set.requests.some((value) => value.id === id) ||
      set.requests.length !== set.requiredCount
    )
      return false;
    const { condition, historyId, rootRunId } = set;
    const batch: Batch = this.#batches.get(sessionId) ?? {
      condition,
      answers: new Map(),
      submitted: false,
    };
    if (batch.condition !== condition || batch.submitted || batch.answers.has(id)) return false;
    batch.answers.set(id, { ...content, requestId: id });
    this.#batches.set(sessionId, batch);
    this.#changed();
    if (batch.answers.size !== set.requiredCount) return true;
    const answers = set.requests.map((current) => batch.answers.get(current.id)!);
    const rejected = () => {
      if (this.#batches.get(sessionId) !== batch) return;
      this.#batches.delete(sessionId);
      this.#changed();
    };
    const accepted = entry.actions.respond(
      { sessionId, historyId, rootRunId, condition, answers },
      () => {
        if (this.#batches.get(sessionId) !== batch) return;
        batch.submitted = true;
        this.#changed();
      },
      rejected,
    );
    if (!accepted) rejected();
    return accepted;
  }

  state(sessionId: string, requestId: string): SubmissionState {
    const batch = this.#batches.get(sessionId);
    if (!batch?.answers.has(requestId)) return "unsubmitted";
    return batch.submitted ? "accepted" : "pending";
  }

  subscribe = (listener: () => void) => {
    if (this.#retired) return () => {};
    this.#listeners.add(listener);
    return () => this.#listeners.delete(listener);
  };

  discard() {
    if (!this.#batches.size) return;
    this.#batches.clear();
    this.#changed();
  }

  retire() {
    this.#retired = true;
    this.#unsubscribe();
    this.discard();
    this.#listeners.clear();
  }

  #changed() {
    for (const listener of this.#listeners) listener();
  }
}
