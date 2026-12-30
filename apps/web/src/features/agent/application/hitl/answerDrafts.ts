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
        if (sessions[sessionId]?.view.requests[0]?.answer.condition !== batch.condition) {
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
    const { condition } = request.answer;
    if (this.#retired || !entry?.actions || !condition) return false;
    const { requests } = entry.view;
    if (!requests.some((value) => value.id === id && value.answer.condition === condition)) {
      return false;
    }
    const { historyId, rootRunId } = request;
    const batch: Batch = this.#batches.get(sessionId) ?? {
      condition,
      answers: new Map(),
      submitted: false,
    };
    if (batch.condition !== condition || batch.submitted || batch.answers.has(id)) return false;
    batch.answers.set(id, { ...content, requestId: id });
    this.#batches.set(sessionId, batch);
    this.#changed();
    if (batch.answers.size !== requests.length) return true;
    const answers = requests.map((current) => batch.answers.get(current.id)!);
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

  waiting(requests: readonly Request[]): readonly Request[] {
    return requests.filter(
      ({ sessionId, id, kind, answer }) =>
        kind !== "unavailable" && answer.condition && this.state(sessionId, id) === "unsubmitted",
    );
  }

  /** The request to answer next, and the last one answered until the Runtime has them all. */
  inTurn(requests: readonly Request[], pickedItemId?: string): Request | undefined {
    const waiting = this.waiting(requests);
    if (waiting.length > 0) {
      return waiting.find(({ itemId }) => itemId === pickedItemId) ?? waiting[0];
    }
    const batch = requests[0] && this.#batches.get(requests[0].sessionId);
    if (!batch || batch.submitted) return undefined;
    const last = [...batch.answers.keys()].at(-1);
    return requests.find(({ id }) => id === last);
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
    for (const listener of this.#listeners) {
      listener();
    }
  }
}
