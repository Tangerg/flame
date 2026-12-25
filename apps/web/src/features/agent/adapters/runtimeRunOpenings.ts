import {
  createMutationSettler,
  MutationLookupError,
  mutationSettlementIsUnknown,
  type MutationPromise,
  type FlameClient,
  type Responded,
  type Started,
  type StartRunRequest,
  type RespondRunRequest,
} from "@flame/runtime-client";
import type { DraftPart } from "@/features/agent/public/contentBlock";
import { type AgentOpeningAcceptance } from "@/features/agent/application/input/inputSubmission";
import { stageInput } from "./runtimeContent";

/** A command the Runtime has, or is asked about until it says. */
export interface SentOpening {
  readonly idempotencyKey: string;
  readonly sessionId: string;
  readonly input?: DraftPart[];
  /** What the Runtime says in the end, over whichever connection. */
  readonly answered: Promise<AgentOpeningAcceptance>;
  retry(): Promise<AgentOpeningAcceptance>;
}

export function acceptedOpening(
  sessionId: string,
  result: Started | Responded,
): AgentOpeningAcceptance {
  return {
    status: "accepted",
    sessionId,
    runId: "runId" in result ? result.runId : result.rootRunId,
    userItemId: result.delivery?.userItemId,
  };
}

export class RuntimeRunOpenings {
  constructor(private readonly runtimeClient: () => FlameClient) {}
  readonly #settler = createMutationSettler();
  readonly #unanswered = new Map<
    string,
    { opening: SentOpening; answer: PromiseWithResolvers<AgentOpeningAcceptance> }
  >();
  #connection = new AbortController();

  sent(idempotencyKey: string): SentOpening | undefined {
    return this.#unanswered.get(idempotencyKey)?.opening;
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

  accepted(idempotencyKey: string, acceptance: AgentOpeningAcceptance): void {
    this.#unanswered.get(idempotencyKey)?.answer.resolve(acceptance);
    this.#unanswered.delete(idempotencyKey);
  }

  async follow(
    idempotencyKey: string,
    attempt: Promise<AgentOpeningAcceptance>,
  ): Promise<AgentOpeningAcceptance> {
    try {
      const acceptance = await attempt;
      this.accepted(idempotencyKey, acceptance);
      return acceptance;
    } catch (error) {
      if (!mutationSettlementIsUnknown(error)) {
        this.#unanswered.get(idempotencyKey)?.answer.reject(error);
        this.#unanswered.delete(idempotencyKey);
      }
      throw error;
    }
  }

  #open<T extends Started | Responded>(
    sessionId: string,
    open: (signal: AbortSignal) => MutationPromise<T>,
    input?: DraftPart[],
    onSent?: (opening: SentOpening) => void,
  ): Promise<AgentOpeningAcceptance> {
    const attempt = async (
      open: (signal: AbortSignal) => MutationPromise<T>,
      onCommand?: (command: MutationPromise<T>) => void,
    ) =>
      acceptedOpening(
        sessionId,
        await this.#settler.settle(open, { parent: this.#connection.signal, onCommand }),
      );
    let sent: SentOpening | undefined;
    const first = attempt(open, ({ idempotencyKey, retry }) => {
      const answer = Promise.withResolvers<AgentOpeningAcceptance>();
      void answer.promise.catch(() => {});
      sent = {
        idempotencyKey,
        sessionId,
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
    if (this.runtimeClient() !== client)
      throw new Error("the Runtime was replaced while preparing the draft");
    return this.#open(
      target.sessionId,
      (signal) => client.runs.start({ target, input }, signal),
      draft,
      onSent,
    );
  }

  respond(request: RespondRunRequest) {
    const client = this.runtimeClient();
    return this.#open(request.sessionId, (signal) => client.runs.respond(request, signal));
  }

  /** Another store knows nothing of what was sent to this one. */
  forget() {
    this.#unanswered.clear();
  }

  dispose() {
    this.#settler.dispose();
  }
}
