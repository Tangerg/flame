import {
  createMutationSettler,
  openingKeyDigest,
  type SessionView,
  type SessionKey,
  RunHistoryRemovedError,
  type RunAdmission,
  MutationLookupError,
  mutationSettlementIsUnknown,
  type MutationPromise,
  type FlameClient,
  type Responded,
  type Started,
  type StartRunRequest,
  type RespondRunRequest,
} from "@flame/runtime-client";
import type { AgentOpeningCommand } from "@/features/agent/application/runtimeGateway";
import type { DraftPart } from "@/features/agent/public/contentBlock";
import { stageInput } from "./runtimeContent";

/** A command the Runtime has, or is asked about until it says. */
export interface SentOpening {
  readonly idempotencyKey: string;
  readonly sessionId: string;
  readonly input?: DraftPart[];
  /** What the Runtime says in the end, over whichever connection. */
  readonly answered: Promise<RunAdmission>;
  retry(): Promise<RunAdmission>;
}

export function acceptedOpening(target: SessionKey, result: Started | Responded): RunAdmission {
  return {
    status: "accepted",
    sessionId: target.sessionId,
    historyId: target.historyId,
    runId: "runId" in result ? result.runId : result.rootRunId,
    userItemId: result.delivery?.userItemId,
  };
}

export class RuntimeRunOpenings {
  constructor(private readonly runtimeClient: () => FlameClient) {}
  readonly #settler = createMutationSettler();
  readonly #unanswered = new Map<
    string,
    { opening: SentOpening; answer: PromiseWithResolvers<RunAdmission> }
  >();
  #connection = new AbortController();

  sent(idempotencyKey: string): SentOpening | undefined {
    return this.#unanswered.get(idempotencyKey)?.opening;
  }

  /** A watch may show an opening before its receipt arrives. Only the receipt settles the command. */
  async publishedItems(view: SessionView, recovered: readonly AgentOpeningCommand[]) {
    const keys = new Set<string>();
    for (const { opening } of this.#unanswered.values()) {
      if (opening.sessionId === view.info.card.session.id && opening.input) {
        keys.add(opening.idempotencyKey);
      }
    }
    for (const command of recovered) {
      if (command.operation === "start") keys.add(command.idempotencyKey);
    }
    const items = new Map<string, string>();
    for (const key of keys) {
      const digest = await openingKeyDigest(key);
      const run = view.items.runs.find((run) => run.openingKeyDigest === digest);
      if (run?.openingItemId) items.set(key, run.openingItemId);
    }
    return items;
  }

  /** Asks a new connection about everything the last one left open. */
  resume() {
    // A line can die without a word, and what was asked over it would wait for its deadline.
    this.#connection.abort(new MutationLookupError(new Error("the connection was replaced")));
    this.#connection = new AbortController();
    return [...this.#unanswered.values()].map(({ opening }) => ({
      sessionId: opening.sessionId,
      opening: opening.retry(),
    }));
  }

  settle(idempotencyKey: string, acceptance: RunAdmission): void {
    this.#unanswered.get(idempotencyKey)?.answer.resolve(acceptance);
    this.#unanswered.delete(idempotencyKey);
  }

  async follow(idempotencyKey: string, attempt: Promise<RunAdmission>): Promise<RunAdmission> {
    try {
      const admission = await attempt;
      this.settle(idempotencyKey, admission);
      return admission;
    } catch (error) {
      if (error instanceof RunHistoryRemovedError) {
        this.settle(idempotencyKey, error.admission);
        return error.admission;
      }
      if (!mutationSettlementIsUnknown(error)) {
        this.#unanswered.get(idempotencyKey)?.answer.reject(error);
        this.#unanswered.delete(idempotencyKey);
      }
      throw error;
    }
  }

  #open<T extends Started | Responded>(
    target: SessionKey,
    open: (signal: AbortSignal) => MutationPromise<T>,
    input?: DraftPart[],
    onSent?: (opening: SentOpening) => void,
  ): Promise<RunAdmission> {
    const attempt = async (
      open: (signal: AbortSignal) => MutationPromise<T>,
      onCommand?: (command: MutationPromise<T>) => void,
    ) =>
      acceptedOpening(
        target,
        await this.#settler.settle(open, { parent: this.#connection.signal, onCommand }),
      );
    let sent: SentOpening | undefined;
    const first = attempt(open, ({ idempotencyKey, retry }) => {
      const answer = Promise.withResolvers<RunAdmission>();
      void answer.promise.catch(() => {});
      sent = {
        idempotencyKey,
        sessionId: target.sessionId,
        input,
        answered: answer.promise,
        retry: () =>
          this.follow(
            idempotencyKey,
            attempt((signal) => retry({ signal })),
          ),
      };
      this.#unanswered.set(idempotencyKey, { opening: sent, answer });
      onSent?.(sent);
    });
    return sent ? this.follow(sent.idempotencyKey, first) : first;
  }

  async start(
    target: Extract<StartRunRequest["target"], { kind: "existing" }>,
    draft: DraftPart[],
    onSent: (opening: SentOpening) => void,
  ) {
    const client = this.runtimeClient();
    const input = await stageInput(client, draft);
    if (this.runtimeClient() !== client) {
      throw new Error("the Runtime was replaced while preparing the draft");
    }
    return this.#open(
      target,
      (signal) => client.runs.start({ target, input }, signal),
      draft,
      onSent,
    );
  }

  respond(request: RespondRunRequest) {
    const client = this.runtimeClient();
    return this.#open(request, (signal) => client.runs.respond(request, signal));
  }

  /** Another store knows nothing of what was sent to this one. */
  forget() {
    this.#unanswered.clear();
  }

  dispose() {
    this.#settler.dispose();
  }
}
