import {
  asSessionId,
  createMutationSettler,
  isErrorType,
  type FlameClient,
  readTaskCatalog,
  withEarlierHistory,
} from "@flame/runtime-client";
import type {
  AgentRuntimeGateway,
  SessionForkReview,
  SessionForkProposal,
  PendingHistoryAction,
  RecoveredOpening,
  AgentOpeningCommand,
  RecordedRunCommand,
  AgentUnresolvedSteer,
} from "@/features/agent/application/runtimeGateway";
import type { HistoryPreview } from "@flame/runtime-client/wire";
import type { AgentSharedMaterial } from "@/features/agent/application/session/sharedMaterial";
import { pendingInput, stageInput, openingDraft, RecordedContents } from "./runtimeContent";
import {
  runtimeSessionMaterial,
  unresolvedOpening,
  unresolvedSteer,
} from "./runtimeSessionMaterial";
import type { AgentCommands } from "@/features/agent/application/agentCommandOwner";
import { readRuntimeSessionSummary, runtimeSessionSummary } from "./runtimeSessionSummary";

import { RuntimeRunOpenings } from "./runtimeRunOpenings";
import { readShownPages } from "./sessionHistory";
export class RuntimeAgentGateway implements AgentRuntimeGateway {
  constructor(
    private readonly runtimeClient: () => FlameClient,
    private readonly sharedMaterial: AgentSharedMaterial,
    private readonly commands: AgentCommands,
  ) {
    this.runOpenings = new RuntimeRunOpenings(runtimeClient);
  }
  readonly runOpenings: RuntimeRunOpenings;

  readonly #contents = new RecordedContents();
  #sessionMutations = createMutationSettler();
  async setSessionModel(input: Parameters<AgentRuntimeGateway["setSessionModel"]>[0]) {
    const client = this.runtimeClient();
    await this.#sessionMutations.settle((signal) => client.sessions.setDefaults(input, signal));
  }
  async createSession({
    workspaceId,
    projectId,
    model,
  }: Parameters<AgentRuntimeGateway["createSession"]>[0]) {
    const client = this.runtimeClient();
    const session = await this.#sessionMutations.settle((signal) =>
      client.sessions.create({ workspaceId, model, ...(projectId ? { projectId } : {}) }, signal),
    );
    return runtimeSessionSummary(client, session.card);
  }

  loadSessionSummary(sessionId: string, signal?: AbortSignal) {
    return readRuntimeSessionSummary(this.runtimeClient(), sessionId, signal);
  }

  async deleteSession(target: Parameters<AgentRuntimeGateway["deleteSession"]>[0]) {
    try {
      await this.runtimeClient().sessions.delete({
        sessionId: target.id,
        historyId: target.historyId,
        version: target.version,
        expectedLatestRootId: target.lastRootId ?? null,
      });
    } catch (error) {
      if (isErrorType(error, "not_found")) return;
      throw error;
    }
  }

  async setFavorite(input: Parameters<AgentRuntimeGateway["setFavorite"]>[0]) {
    await this.runtimeClient().sessions.setFavorite(input);
  }

  async acknowledgeEffects(input: Parameters<AgentRuntimeGateway["acknowledgeEffects"]>[0]) {
    const client = this.runtimeClient();
    await this.#sessionMutations.settle((signal) =>
      client.sessions.acknowledgeEffects(input, signal),
    );
  }

  async previewSessionFork(
    proposal: SessionForkProposal,
    signal?: AbortSignal,
  ): Promise<SessionForkReview> {
    const client = this.runtimeClient();
    const review = await client.history.preview(proposal, signal);
    if (!proposal.newTask) return { kind: "shared", review };
    const destination = review.worktree?.plannedRoot.hostPath;
    if (!destination || !review.worktree) throw new Error("missing checkout review");
    const patch = new TextDecoder("utf-8", { fatal: true }).decode(
      await client.content.read(review.worktree.patch, signal),
    );
    return { kind: "new", review, destination, patch };
  }

  async listAvailableTaskWorktrees(workspaceId: string, signal?: AbortSignal) {
    const client = this.runtimeClient();
    const { items } = await readTaskCatalog(client, { workspaceId }, signal);
    return items.flatMap(({ task, location }) =>
      location?.state === "ready" && location.root.hostPath && location.id !== workspaceId
        ? [{ id: task.id, workspaceId: location.id, path: location.root.hostPath }]
        : [],
    );
  }

  async forkSession(review: HistoryPreview) {
    const client = this.runtimeClient();
    const fork = await this.#sessionMutations.settle((signal) =>
      client.history.fork(review, signal),
    );
    return fork.session.id;
  }

  async loadSessionMaterial(
    sessionId: string,
    { baseline, shown, signal }: Parameters<AgentRuntimeGateway["loadSessionMaterial"]>[1],
  ) {
    const client = this.runtimeClient();
    const commandOwner = this.commands.current();
    const sid = asSessionId(sessionId);
    try {
      // A bound Session learns of a Run through its watch, even if the receipt arrives first.
      const commands = await client.runs.recoverCommands(signal, sessionId);
      signal?.throwIfAborted();
      let observed = baseline;
      if (!observed) {
        const snapshot = await client.sessions.snapshot(
          { sessionId: sid, itemLimit: client.maximumPageSize },
          signal,
        );
        const earlier = await readShownPages(client, snapshot, shown, signal);
        observed = withEarlierHistory(snapshot, ...earlier);
      }
      const material = await runtimeSessionMaterial(
        client,
        this.sharedMaterial,
        this.#contents,
        observed,
        signal,
      );
      const unresolvedOpenings: AgentOpeningCommand[] = [];
      const unresolvedSteers: AgentUnresolvedSteer[] = [];
      const recorded: RecordedRunCommand[] = [];
      for (const command of commands) {
        const { observation, idempotencyKey, operation } = command;
        if (observation.type === "recorded") {
          const { admission, acknowledge } = observation;
          if (operation === "steer") {
            recorded.push({
              operation,
              idempotencyKey,
              admission,
              input: pendingInput(command.params.input),
              acknowledge,
            });
          } else {
            recorded.push({
              operation,
              idempotencyKey,
              admission,
              acknowledge: () => {
                this.runOpenings.settle(idempotencyKey, admission);
                acknowledge();
              },
            });
          }
        } else if (command.operation === "steer") {
          if (observation.type === "unknown") {
            console.warn("[session] original steer query failed:", observation.cause);
          }
          unresolvedSteers.push(unresolvedSteer(command));
        } else {
          unresolvedOpenings.push(
            unresolvedOpening(command, observation.type, sessionId, this.runOpenings, () =>
              commandOwner.assertCurrent(),
            ),
          );
        }
      }
      const publishedOpenings = await this.runOpenings.publishedItems(observed, unresolvedOpenings);
      return { ...material, recorded, unresolvedSteers, unresolvedOpenings, publishedOpenings };
    } catch (error) {
      if (isErrorType(error, "not_found")) return null;
      throw error;
    }
  }

  subscribePending(notify: () => void) {
    return this.runtimeClient().commands.subscribePending(notify);
  }

  pendingHistory(sessionId: string): PendingHistoryAction[] {
    const client = this.runtimeClient();
    const forks = client.history
      .pendingForks(sessionId)
      .flatMap<PendingHistoryAction>((original) => {
        const { intent } = original;
        if (intent.kind !== "fork") return [];
        return [
          {
            kind: "fork",
            newTask: intent.newTask,
            key: original.idempotencyKey,
            historyId: intent.historyId,
            runId: intent.boundary.runId,
            workspaceId: intent.workspaceId,
            recover: async () => {
              const result = await this.#sessionMutations.settle(original.recover);
              if (
                result.source.sessionId !== sessionId ||
                result.source.historyId !== intent.historyId
              ) {
                throw new Error("Fork returned another source");
              }
              return { forkedId: result.session.id };
            },
          },
        ];
      });
    const rollbacks = client.history
      .pendingRollbacks(sessionId)
      .flatMap<PendingHistoryAction>((original) => {
        const { intent } = original;
        if (intent.kind !== "rollback") return [];
        return [
          {
            kind: "rollback",
            key: original.idempotencyKey,
            historyId: intent.historyId,
            scope: intent.scope,
            runId: intent.boundary.runId,
            recover: async () => {
              const result = await this.#sessionMutations.settle(original.recover);
              return this.#rollbackOpening(
                client,
                result,
                sessionId,
                intent.historyId,
                intent.boundary.runId,
                undefined,
                intent.handoff ? original.acknowledge : undefined,
              );
            },
          },
        ];
      });
    return [...forks, ...rollbacks];
  }

  async rollbackSession({
    sessionId,
    historyId,
    runId,
    openingItemId,
    scope,
    handoff,
  }: Parameters<AgentRuntimeGateway["rollbackSession"]>[0]) {
    const client = this.runtimeClient();
    const review = await client.history.preview({
      sessionId,
      historyId,
      kind: "rollback",
      scope,
      boundary: { position: "before", runId },
    });
    if (
      scope !== "files" &&
      openingItemId !== undefined &&
      review.openingItemId !== openingItemId
    ) {
      return null;
    }
    let key: string | undefined;
    const result = await this.#sessionMutations.settle(
      (signal) => client.history.rollback(review, signal, handoff ? "composer" : undefined),
      {
        onCommand: (command) => {
          key = command.idempotencyKey;
        },
      },
    );
    const delivery = handoff
      ? client.history.pendingRollbacks(sessionId).find((command) => command.idempotencyKey === key)
      : undefined;
    if (handoff && !delivery) throw new Error("Missing rollback handoff");
    return this.#rollbackOpening(
      client,
      result,
      sessionId,
      historyId,
      runId,
      openingItemId,
      delivery?.acknowledge,
    );
  }

  async #rollbackOpening(
    client: FlameClient,
    result: Awaited<ReturnType<FlameClient["history"]["rollback"]>>,
    sessionId: string,
    historyId: string,
    runId?: string,
    openingItemId?: string,
    acknowledge?: () => void,
  ): Promise<RecoveredOpening> {
    if (
      result.maintenance.sessionId !== sessionId ||
      result.maintenance.priorHistoryId !== historyId ||
      result.maintenance.state !== "committed"
    ) {
      throw new Error("Unexpected history operation");
    }
    const restoredHistoryId = result.maintenance.historyId;
    if (!acknowledge || !result.draft) {
      acknowledge?.();
      return { restoredHistoryId };
    }
    const draft = result.draft;
    if (
      draft.runId !== runId ||
      (openingItemId !== undefined && draft.openingItemId !== openingItemId)
    ) {
      throw new Error("Rollback returned an unrelated opening");
    }
    return {
      restoredHistoryId,
      openingItemId: draft.openingItemId,
      draftId: draft.id,
      userInput: await openingDraft(client, draft.blocks),
      acknowledge,
    };
  }

  resumeOpenings() {
    return this.runOpenings.resume();
  }

  async prepareSteer(
    sessionId: string,
    historyId: string,
    rootRunId: string,
    input: Parameters<AgentRuntimeGateway["prepareSteer"]>[3],
    condition: string,
  ) {
    const client = this.runtimeClient();
    const staged = await stageInput(client, input);
    const command = { sessionId, historyId, rootRunId, condition, input: staged };
    return () => client.runs.steer(command);
  }

  previewAnswer(
    request: Parameters<AgentRuntimeGateway["previewAnswer"]>[0],
    signal?: AbortSignal,
  ) {
    return this.runtimeClient().requests.preview(request, signal);
  }

  async setApprovalMode(request: Parameters<AgentRuntimeGateway["setApprovalMode"]>[0]) {
    return this.runtimeClient().approval.setMode(request);
  }

  async forgetApprovalRule(id: string, version: string) {
    await this.runtimeClient().rules.remove({ ruleId: id, version });
  }

  replaceServerScope(): void {
    const predecessor = this.#sessionMutations;
    this.#sessionMutations = createMutationSettler();
    predecessor.dispose();
    this.runOpenings.forget();
  }

  dispose(): void {
    this.runOpenings.dispose();
    this.#sessionMutations.dispose();
  }
}
