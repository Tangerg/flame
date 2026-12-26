import {
  type RunCommandRecovery,
  type SessionView,
  type FlameClient,
  type Item,
  type Started,
  type Responded,
} from "@flame/runtime-client";
import type {
  AgentOpeningCommand,
  AgentSessionMaterialRead,
  AgentUnresolvedSteer,
} from "@/features/agent/application/runtimeGateway";
import type { AgentSharedMaterial } from "@/features/agent/application/session/sharedMaterial";
import { runtimeRun } from "./runtimeAgentFacts";
import { pendingInput, type MediaPart, type RecordedContents } from "./runtimeContent";
import { acceptedOpening, type RuntimeRunOpenings } from "./runtimeRunOpenings";

export async function runtimeSessionMaterial(
  client: FlameClient,
  shared: AgentSharedMaterial,
  contents: RecordedContents,
  observed: SessionView,
  signal?: AbortSignal,
): Promise<AgentSessionMaterialRead> {
  const { card, current } = observed.info;
  const { runs, inputs, next } = observed.items;
  const items: Item[] = [];
  const media = new Map<string, MediaPart>();
  const addMedia = async (blocks: Parameters<RecordedContents["media"]>[1]) => {
    for (const [ref, part] of await contents.media(client, blocks, signal)) media.set(ref, part);
  };
  for (const recorded of observed.items.items.toReversed()) {
    const item = await contents.item(client, recorded, signal);
    if (item.body.type === "message") await addMedia(item.body.blocks);
    items.push(item);
  }
  for (const { blocks } of inputs) await addMedia(blocks);
  signal?.throwIfAborted();
  return {
    observed,
    snapshot: {
      historyId: card.session.historyId,
      items,
      runs: runs.map(runtimeRun),
      inputs,
      media,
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
    runId: command.params.rootRunId,
    input: pendingInput(command.params.input),
    retry: () => command.retry(),
  };
}

export function unresolvedOpening(
  command: RecoveredOpening,
  receipt: "notRecorded" | "unknown",
  sessionId: string,
  openings: RuntimeRunOpenings,
  assertCurrent: () => void,
): AgentOpeningCommand {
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
        opening.then((result) => acceptedOpening(sessionId, result)),
      );
    },
  };
}
