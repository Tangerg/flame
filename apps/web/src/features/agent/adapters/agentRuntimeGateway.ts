import {
  asSessionId,
  createMutationSettler,
  isErrorType,
  mutationSettlementIsUnknown,
  RpcError,
  type FlameClient,
  type SessionView,
  type MutationSettler,
  readTaskCatalog,
} from "@flame/runtime-client";
import {
  type AgentRuntimeGateway,
  type SessionLocation,
  type AgentSessionCreation,
  type AgentOpeningCommand,
  type AgentSteerInput,
  type AgentUnresolvedSteer,
} from "@/features/agent/application/runtimeGateway";
import { type AgentSharedMaterial } from "@/features/agent/application/session/sharedMaterial";
import { pendingInput, stageInput, openingDraft } from "./runtimeContent";
import {
  recoveredCommandBelongs,
  runtimeSessionMaterial,
  runtimeHistory,
  unresolvedOpening,
  unresolvedSteer,
} from "@/features/agent/adapters/runtimeSessionMaterial";
import { type AgentCommands } from "@/features/agent/application/agentCommandOwner";
import { readRuntimeSessionSummary } from "@/features/agent/adapters/runtimeSessionSummary";

type CreateSessionMutation = ReturnType<FlameClient["sessions"]["create"]>;

async function workspaceIdentity(client: FlameClient, location: SessionLocation): Promise<string> {
  return (
    location.workspaceId ??
    (await client.workspaces.resolve({ kind: "hostPath", path: location.cwd })).id
  );
}

export class RuntimeAgentGateway implements AgentRuntimeGateway {
  constructor(
    private readonly runtimeClient: () => FlameClient,
    private readonly sharedMaterial: AgentSharedMaterial,
    private readonly commands: AgentCommands,
  ) {}

  #sessionMutations = createMutationSettler();
  async createSession(input: Parameters<AgentRuntimeGateway["createSession"]>[0]) {
    const client = this.runtimeClient();
    const workspaceId = await workspaceIdentity(client, input);
    return this.#observeCreation(this.#sessionMutations, (signal) =>
      client.sessions.create(
        {
          workspaceId,
          ...(input.projectId ? { projectId: input.projectId } : {}),
        },
        signal,
      ),
    );
  }

  async #observeCreation(
    settler: MutationSettler,
    open: (signal: AbortSignal) => CreateSessionMutation,
  ): Promise<AgentSessionCreation> {
    let original: CreateSessionMutation | undefined;
    try {
      const session = await settler.settle((signal) => {
        original = open(signal);
        return original;
      });
      return { type: "confirmed", sessionId: session.card.session.id };
    } catch (error) {
      const command = original;
      if (!command || !mutationSettlementIsUnknown(error)) throw error;
      return {
        type: "unconfirmed",
        idempotencyKey: command.idempotencyKey,
        retry: () => this.#observeCreation(settler, (signal) => command.retry({ signal })),
      };
    }
  }

  loadSessionSummary(sessionId: string, signal?: AbortSignal) {
    return readRuntimeSessionSummary(this.runtimeClient(), sessionId, signal);
  }

  async loadProjectWorkspaceId(projectId: string) {
    for await (const workspace of this.runtimeClient().workspaces.list({ projectId })) {
      if (workspace.state === "ready") return workspace.id;
    }
    return undefined;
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

  async updateSession({
    sessionId,
    location,
    ...patch
  }: Parameters<AgentRuntimeGateway["updateSession"]>[0]) {
    const client = this.runtimeClient();
    const session = await client.sessions.update({
      sessionId: asSessionId(sessionId),
      ...patch,
      ...(location ? { workspaceId: await workspaceIdentity(client, location) } : {}),
    });
    const saved = await readRuntimeSessionSummary(client, session.id);
    if (!saved) throw new Error("updated session no longer exists");
    return saved;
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
    const boundary = input.fromRunId
      ? { position: "through" as const, runId: input.fromRunId }
      : { position: "latest" as const };
    const recover = client.history.pendingFork({
      sessionId: input.sessionId,
      boundary,
      newTask: !!input.review?.worktree,
    });
    if (recover) return (await this.#sessionMutations.settle(recover)).session.id;
    const review =
      input.review ??
      (await this.#previewFork(input.sessionId, input.fromRunId, false, input.expectedWorkspaceId));
    if (review.proposal.sessionId !== input.sessionId)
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
      const commands = await client.runs.recoverCommands(signal);
      signal?.throwIfAborted();
      const snapshot =
        baseline && commands.length === 0
          ? baseline
          : await client.sessions.snapshot({ sessionId: sid }, signal);
      if (snapshot.info.card.session.id !== sessionId)
        throw new Error("snapshot belongs to a different session");
      const material = await runtimeSessionMaterial(client, this.sharedMaterial, snapshot, signal);
      const unresolvedOpenings: AgentOpeningCommand[] = [];
      const retiredSteers: AgentSteerInput[] = [];
      const unresolvedSteers: AgentUnresolvedSteer[] = [];
      const acknowledge: Array<() => void> = [];
      for (const command of commands) {
        if (!recoveredCommandBelongs(command, sessionId)) continue;
        const { observation } = command;
        if (observation.type === "recorded") {
          acknowledge.push(observation.acknowledge);
          if (command.operation === "steer" && observation.expired) {
            const id = observation.receipt.refs.find((ref) => ref.type === "Item")?.id;
            if (!id) throw new Error("steer receipt omitted the input item");
            retiredSteers.push({
              runId: command.params.rootRunId,
              userItemId: id,
              input: pendingInput(command.params.input),
            });
          }
        } else if (command.operation === "steer") {
          if (observation.type === "unknown")
            console.warn("[session] original steer query failed:", observation.cause);
          unresolvedSteers.push(unresolvedSteer(command));
        } else {
          unresolvedOpenings.push(
            unresolvedOpening(command, observation.type, sessionId, () =>
              commandOwner.assertCurrent(),
            ),
          );
        }
      }
      material.retiredSteers = retiredSteers;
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

  async loadSessionUsage(sessionId: string, signal?: AbortSignal) {
    const report = await this.runtimeClient().usage.report(
      { sessionId: asSessionId(sessionId) },
      signal,
    );
    return report.totals;
  }

  async rollbackSession({
    sessionId,
    historyId,
    runId,
    openingItemId,
    scope,
  }: Parameters<AgentRuntimeGateway["rollbackSession"]>[0]) {
    const client = this.runtimeClient();
    const source = { sessionId, boundary: { position: "before" as const, runId }, scope };
    const recover = client.history.pendingRollback(source);
    const commit = async () => {
      if (recover) return this.#sessionMutations.settle(recover);
      const review = await client.history.preview({
        ...source,
        kind: "rollback",
        historyId:
          historyId ?? (await client.sessions.get(asSessionId(sessionId))).card.session.historyId,
      });
      if (
        scope !== "files" &&
        openingItemId !== undefined &&
        review.openingItemId !== openingItemId
      )
        return null;
      return this.#sessionMutations.settle((signal) => client.history.rollback(review, signal));
    };
    const result = await commit();
    if (!result) return null;
    if (result.maintenance.sessionId !== sessionId || result.maintenance.state !== "committed")
      throw new Error("unexpected history operation");
    if (!result.draft) return { recovered: !!recover };
    const draft = result.draft;
    if (
      draft.runId !== runId ||
      (openingItemId !== undefined && draft.openingItemId !== openingItemId)
    )
      throw new Error("rollback returned an unrelated opening");
    return {
      draftId: draft.id,
      userInput: await openingDraft(client, draft.blocks),
      recovered: !!recover,
    };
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
    return !(error instanceof RpcError) || mutationSettlementIsUnknown(error);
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

  async setPlanMode(request: Parameters<AgentRuntimeGateway["setPlanMode"]>[0]) {
    return this.runtimeClient().approval.setPlanMode(request);
  }

  async forgetApprovalRule(id: string, version: string) {
    await this.runtimeClient().rules.remove({ ruleId: id, version });
  }

  replaceServerScope(): void {
    const predecessor = this.#sessionMutations;
    this.#sessionMutations = createMutationSettler();
    predecessor.dispose();
  }

  dispose(): void {
    this.#sessionMutations.dispose();
  }
}
