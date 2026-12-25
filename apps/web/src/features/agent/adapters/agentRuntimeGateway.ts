import {
  asSessionId,
  createMutationSettler,
  isErrorType,
  mutationSettlementIsUnknown,
  RpcError,
  RpcTransportError,
  type FlameClient,
  type SessionView,
  readTaskCatalog,
} from "@flame/runtime-client";
import {
  type AgentRuntimeGateway,
  type PendingHistoryAction,
  type RecoveredOpening,
  type AgentOpeningCommand,
  type AgentSteerInput,
  type AgentUnresolvedSteer,
} from "@/features/agent/application/runtimeGateway";
import { type AgentSharedMaterial } from "@/features/agent/application/session/sharedMaterial";
import { pendingInput, stageInput, openingDraft } from "./runtimeContent";
import {
  runtimeSessionMaterial,
  type SessionPages,
  runtimeHistory,
  unresolvedOpening,
  unresolvedSteer,
} from "@/features/agent/adapters/runtimeSessionMaterial";
import { type AgentCommands } from "@/features/agent/application/agentCommandOwner";
import {
  readRuntimeSessionSummary,
  runtimeSessionSummary,
} from "@/features/agent/adapters/runtimeSessionSummary";

import { RuntimeRunOpenings } from "./runtimeRunOpenings";
export class RuntimeAgentGateway implements AgentRuntimeGateway {
  constructor(
    private readonly runtimeClient: () => FlameClient,
    private readonly sharedMaterial: AgentSharedMaterial,
    private readonly commands: AgentCommands,
  ) {
    this.runOpenings = new RuntimeRunOpenings(runtimeClient);
  }
  readonly runOpenings: RuntimeRunOpenings;

  readonly #pages: SessionPages = new WeakMap();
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
    return runtimeSessionSummary(client, session);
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
    const client = this.runtimeClient();
    const { preferences } = await client.sessions.get(asSessionId(input.sessionId));
    if (preferences.favorite !== input.favorite)
      await client.sessions.setFavorite({ ...input, version: preferences.version });
  }

  async acknowledgeEffects(input: Parameters<AgentRuntimeGateway["acknowledgeEffects"]>[0]) {
    const client = this.runtimeClient();
    await this.#sessionMutations.settle((signal) =>
      client.sessions.acknowledgeEffects(input, signal),
    );
  }

  async #previewFork(
    sessionId: string,
    fromRunId?: string,
    newTask = false,
    expectedWorkspaceId?: string,
    signal?: AbortSignal,
  ) {
    const client = this.runtimeClient();
    const {
      card: { session },
    } = await client.sessions.get(asSessionId(sessionId), signal);
    const { workspaceId, projectId, isolated, historyId } = session;
    if (expectedWorkspaceId && workspaceId !== expectedWorkspaceId)
      throw new Error("the session workspace has changed");
    return client.history.preview(
      {
        sessionId,
        historyId,
        kind: "fork",
        boundary: fromRunId ? { position: "through", runId: fromRunId } : { position: "latest" },
        destination: { workspaceId, projectId, isolated },
        newTask,
      },
      signal,
    );
  }
  async previewSessionFork(sessionId: string, signal?: AbortSignal) {
    const client = this.runtimeClient();
    const review = await this.#previewFork(sessionId, undefined, true, undefined, signal);
    const destination = review.worktree?.plannedRoot?.hostPath;
    if (!destination || !review.worktree) throw new Error("missing checkout review");
    const patch = new TextDecoder("utf-8", { fatal: true }).decode(
      await client.content.read(review.worktree.patch, signal),
    );
    return { review, destination, patch };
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

  async forkSession(input: Parameters<AgentRuntimeGateway["forkSession"]>[0]) {
    const client = this.runtimeClient();
    const review =
      input.review ??
      (await this.#previewFork(input.sessionId, input.fromRunId, false, input.expectedWorkspaceId));
    if (
      review.proposal.kind !== "fork" ||
      review.proposal.sessionId !== input.sessionId ||
      (input.expectedWorkspaceId &&
        review.proposal.destination?.workspaceId !== input.expectedWorkspaceId) ||
      review.proposal.boundary.runId !== input.fromRunId
    )
      throw new Error("the fork review belongs to another session");
    const fork = await this.#sessionMutations.settle((signal) =>
      client.history.fork(review, signal),
    );
    return fork.session.id;
  }

  async loadSessionSnapshot(sessionId: string, signal?: AbortSignal, baseline?: SessionView) {
    const client = this.runtimeClient();
    const commandOwner = this.commands.current();
    const sid = asSessionId(sessionId);
    try {
      // Observe receipts before reading material so the transcript and all Run
      // states reflect one Runtime snapshot taken after those observations.
      const commands = await client.runs.recoverCommands(signal, sessionId);
      signal?.throwIfAborted();
      const snapshot =
        baseline && commands.length === 0
          ? baseline
          : await client.sessions.snapshot({ sessionId: sid }, signal);
      if (snapshot.info.card.session.id !== sessionId)
        throw new Error("snapshot belongs to a different session");
      const material = await runtimeSessionMaterial(
        client,
        this.sharedMaterial,
        snapshot,
        signal,
        this.#pages,
      );
      const unresolvedOpenings: AgentOpeningCommand[] = [];
      const retiredSteers: AgentSteerInput[] = [];
      const recordedSteers: NonNullable<typeof material.recordedSteers> = [];
      const unresolvedSteers: AgentUnresolvedSteer[] = [];
      const acknowledge: Array<() => void> = [];
      for (const command of commands) {
        const { observation } = command;
        if (observation.type === "recorded") {
          acknowledge.push(observation.acknowledge);
          const recorded = (type: string) =>
            observation.receipt.refs.find((ref) => ref.type === type)?.id;
          const { idempotencyKey } = command;
          const userItemId = recorded("Item");
          if (command.operation === "steer") {
            if (!userItemId) throw new Error("steer receipt omitted the input item");
            const { rootRunId: runId, input } = command.params;
            if (observation.expired)
              retiredSteers.push({ runId, userItemId, input: pendingInput(input) });
            else recordedSteers.push({ idempotencyKey, userItemId });
          } else {
            const runId = recorded("Run");
            if (!runId) throw new Error("opening receipt omitted its Run");
            acknowledge.push(() =>
              this.runOpenings.accepted(idempotencyKey, {
                status: "accepted",
                sessionId,
                runId,
                userItemId,
              }),
            );
          }
        } else if (command.operation === "steer") {
          if (observation.type === "unknown")
            console.warn("[session] original steer query failed:", observation.cause);
          unresolvedSteers.push(unresolvedSteer(command));
        } else {
          unresolvedOpenings.push(
            unresolvedOpening(command, observation.type, sessionId, this.runOpenings, () =>
              commandOwner.assertCurrent(),
            ),
          );
        }
      }
      material.retiredSteers = retiredSteers;
      material.recordedSteers = recordedSteers;
      material.unresolvedSteers = unresolvedSteers;
      material.unresolvedOpenings = unresolvedOpenings;
      if (acknowledge.length)
        material.acknowledgeRecoveredCommands = () => {
          for (const command of acknowledge) command();
        };
      return material;
    } catch (error) {
      if (isErrorType(error, "not_found")) return null;
      throw error;
    }
  }

  async loadSessionHistoryPage(
    sessionId: string,
    historyId: string,
    beforeItems: string,
    signal?: AbortSignal,
  ) {
    const client = this.runtimeClient();
    const key = { sessionId, historyId };
    const page = await client.items.list({ ...key, order: "desc", cursor: beforeItems }, signal);
    return runtimeHistory(client, key, page, signal);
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
            key: original.idempotencyKey,
            historyId: intent.historyId,
            runId: intent.boundary.runId,
            workspaceId: intent.workspaceId,
            recover: async () => {
              const result = await this.#sessionMutations.settle(original.recover);
              if (
                result.source.sessionId !== sessionId ||
                result.source.historyId !== intent.historyId
              )
                throw new Error("Fork returned another source");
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
    const originalHistory =
      historyId ?? (await client.sessions.get(asSessionId(sessionId))).card.session.historyId;
    const review = await client.history.preview({
      sessionId,
      historyId: originalHistory,
      kind: "rollback",
      scope,
      boundary: { position: "before", runId },
    });
    if (scope !== "files" && openingItemId !== undefined && review.openingItemId !== openingItemId)
      return null;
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
      originalHistory,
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
    )
      throw new Error("Unexpected history operation");
    const restoredHistoryId = result.maintenance.historyId;
    if (!acknowledge || !result.draft) {
      acknowledge?.();
      return { restoredHistoryId };
    }
    const draft = result.draft;
    if (
      draft.runId !== runId ||
      (openingItemId !== undefined && draft.openingItemId !== openingItemId)
    )
      throw new Error("Rollback returned an unrelated opening");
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

  isInputReceiptUnknown(error: unknown): boolean {
    // The Runtime can turn a command away before it reads it, in the reply to the request itself.
    const replied = error instanceof RpcError || error instanceof RpcTransportError;
    return !replied || mutationSettlementIsUnknown(error);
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
