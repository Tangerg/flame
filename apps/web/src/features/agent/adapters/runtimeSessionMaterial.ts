import type {
  RunCommandRecovery,
  SessionView,
  FlameClient,
  Started,
  Responded,
} from "@flame/runtime-client";
import type {
  AgentOpeningCommand,
  AgentUnresolvedSteer,
} from "@/features/agent/application/runtimeGateway";
import type { AgentSharedMaterial } from "@/features/agent/application/session/sharedMaterial";
import { runtimeRun } from "./runtimeAgentFacts";
import { pendingInput, type RecordedContents } from "./runtimeContent";
import { acceptedOpening, type RuntimeRunOpenings } from "./runtimeRunOpenings";
import { wholeTurns } from "./sessionHistory";

export async function runtimeSessionMaterial(
  client: FlameClient,
  shared: AgentSharedMaterial,
  contents: RecordedContents,
  observed: SessionView,
  signal?: AbortSignal,
) {
  const { card, current } = observed.info;
  const { items: recorded, runs, inputs, next } = wholeTurns(observed.items);
  const items = await Promise.all(
    recorded.toReversed().map((item) => contents.item(client, item, signal)),
  );
  const shown = items.flatMap(({ body }) => {
    const blocks = body.type === "message" ? body.blocks : body.type === "tool" && body.result;
    return blocks ? [blocks] : [];
  });
  const parts = await Promise.all(
    [...shown, ...inputs.map(({ blocks }) => blocks)].map((blocks) =>
      contents.media(client, blocks, signal),
    ),
  );
  signal?.throwIfAborted();
  return {
    snapshot: {
      session: card.session,
      currentRootId: card.activeRootId ?? card.lastRoot?.id ?? null,
      annotationCount: observed.info.annotationCount,
      items,
      runs: runs.map(runtimeRun),
      inputs,
      media: new Map(parts.flatMap((part) => [...part])),
      beforeItems: next,
      requests: observed.requests,
      start: current.start,
      unresolved: current.unresolved,
      plan: current.plan,
    },
    projectAssociatedSharedMaterial: shared.stage(card.session.id, observed),
  };
}

type RecoveredSteer = Extract<RunCommandRecovery, { operation: "steer" }>;
type RecoveredOpening = Exclude<RunCommandRecovery, { operation: "steer" }>;

export function unresolvedSteer(command: RecoveredSteer): AgentUnresolvedSteer {
  return {
    idempotencyKey: command.idempotencyKey,
    historyId: command.params.historyId,
    runId: command.params.rootRunId,
    input: pendingInput(command.params.input),
    retry: () => command.retry(),
  };
}

export function unresolvedOpening(
  command: RecoveredOpening,
  receipt: "notRecorded" | "unknown",
  openings: RuntimeRunOpenings,
  assertCurrent: () => void,
): AgentOpeningCommand {
  const target = command.operation === "start" ? command.params.target : command.params;
  if (!target.historyId) throw new Error("a pending session command must name its history");
  const sent = openings.sent(command.idempotencyKey)?.input;
  const input = command.operation === "start" ? pendingInput(command.params.input) : [];
  return {
    ...(command.operation === "start"
      ? {
          operation: "start" as const,
          options: command.params.options,
          input: sent ?? input,
        }
      : {
          operation: "respond" as const,
          runId: command.params.rootRunId,
          answers: command.params.answers,
        }),
    idempotencyKey: command.idempotencyKey,
    receipt,
    returnable: sent ?? input.filter(({ kind }) => kind === "text"),
    async retry() {
      assertCurrent();
      const opening: Promise<Started | Responded> = command.retry();
      return openings.follow(
        command.idempotencyKey,
        opening.then((result) => acceptedOpening(target, result)),
      );
    },
  };
}
