import {
  asRunId,
  asSessionId,
  createMutationSettler,
  isErrorType,
  mutationSettlementIsUnknown,
  RpcError,
  type FlameClient,
  type MutationSettler,
} from "@flame/runtime-client";
import {
  type AgentRuntimeGateway,
  type AgentSessionCreation,
  type AgentOpeningCommand,
  type AgentSteerInput,
  type AgentUnresolvedSteer,
} from "@/features/agent/application/runtimeGateway";
import { type AgentSharedMaterial } from "@/features/agent/application/session/sharedMaterial";
import { runtimeItem, runtimeRunFact } from "@/features/agent/adapters/runtimeAgentFacts";
import {
  recoveredCommandBelongs,
  runtimeSessionMaterial,
  unresolvedOpening,
  unresolvedSteer,
} from "@/features/agent/adapters/runtimeSessionMaterial";
import { type AgentCommands } from "@/features/agent/application/agentCommandOwner";
import {
  readRuntimeSessionSummary,
  sessionWorkspace,
} from "@/features/agent/adapters/runtimeSessionSummary";

type CreateSessionMutation = ReturnType<FlameClient["sessions"]["create"]>;

export class RuntimeAgentGateway implements AgentRuntimeGateway {
  constructor(
    private readonly runtimeClient: () => FlameClient,
    private readonly sharedMaterial: AgentSharedMaterial,
    private readonly commands: AgentCommands,
  ) {}

  #sessionMutations = createMutationSettler();
  async createSession(input: Parameters<AgentRuntimeGateway["createSession"]>[0]) {
    const client = this.runtimeClient();
    const { id: workspaceId } = await client.workspaces.resolve({
      kind: "hostPath",
      path: input.cwd,
    });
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

  async loadProjectWorkspace(projectId: string) {
    for await (const workspace of this.runtimeClient().workspaces.list({ projectId })) {
      if (workspace.state === "ready" && workspace.root.hostPath) return workspace.root.hostPath;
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
      if (isErrorType(error, "session_not_found")) return;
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
    cwd,
    ...patch
  }: Parameters<AgentRuntimeGateway["updateSession"]>[0]) {
    const client = this.runtimeClient();
    const workspace = cwd
      ? await client.workspaces.resolve({ kind: "hostPath", path: cwd })
      : undefined;
    const session = await client.sessions.update({
      sessionId: asSessionId(sessionId),
      ...patch,
      ...(workspace ? { workspaceId: workspace.id } : {}),
    });
    const saved = await readRuntimeSessionSummary(client, session.id);
    if (!saved) throw new Error("updated session no longer exists");
    return saved;
  }

  previewSessionFork(sessionId: string, signal?: AbortSignal) {
    return this.runtimeClient().sessions.previewFork({ sessionId: asSessionId(sessionId) }, signal);
  }

  async listAvailableTaskWorktrees(cwd: string, signal?: AbortSignal) {
    const { tasks } = await this.runtimeClient().workspaces.tasks.list(
      { workspace: { path: cwd } },
      signal,
    );
    return tasks.filter((task) => task.available && task.workspace.path !== cwd);
  }

  async forkSession(input: Parameters<AgentRuntimeGateway["forkSession"]>[0]) {
    const client = this.runtimeClient();
    const fork = await this.#sessionMutations.settle(() =>
      client.sessions.fork({
        sessionId: asSessionId(input.sessionId),
        ...(input.fromRunId ? { fromRunId: asRunId(input.fromRunId) } : {}),
        ...(input.expectedWorkspacePath
          ? { expectedWorkspacePath: input.expectedWorkspacePath }
          : {}),
        ...(input.worktree ? { worktree: input.worktree } : {}),
      }),
    );
    return fork.id;
  }

  async loadSessionSnapshot(sessionId: string, signal?: AbortSignal) {
    const client = this.runtimeClient();
    const commandOwner = this.commands.current();
    const sid = asSessionId(sessionId);
    try {
      // Observe receipts before reading material so the transcript and all Run
      // states reflect one Runtime snapshot taken after those observations.
      const commands = await client.runs.recoverCommands(signal);
      signal?.throwIfAborted();
      const snapshot = await client.sessions.snapshot({ sessionId: sid }, signal);
      const material = runtimeSessionMaterial(this.sharedMaterial, sessionId, snapshot);
      const unresolvedOpenings: AgentOpeningCommand[] = [];
      const retiredSteers: AgentSteerInput[] = [];
      const unresolvedSteers: AgentUnresolvedSteer[] = [];
      const acknowledge: Array<() => void> = [];
      const runIds = new Set(snapshot.runs.map((run) => run.id));
      for (const command of commands) {
        if (!recoveredCommandBelongs(command, sessionId, runIds)) continue;
        const { observation } = command;
        if (observation.type === "recorded") {
          acknowledge.push(observation.acknowledge);
          const receipt = observation.acceptance;
          if (
            command.operation === "steer" &&
            receipt.type === "retired" &&
            receipt.userItemId &&
            receipt.input
          ) {
            retiredSteers.push({
              runId: receipt.runId,
              userItemId: receipt.userItemId,
              input: receipt.input,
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
      if (isErrorType(error, "session_not_found")) return null;
      throw error;
    }
  }

  async loadSessionHistoryPage(sessionId: string, beforeItems: string, signal?: AbortSignal) {
    const page = await this.runtimeClient().items.list(
      {
        scope: { type: "session", sessionId: asSessionId(sessionId) },
        order: "desc",
        cursor: beforeItems,
      },
      signal,
    );
    return {
      items: page.items.map(runtimeItem).reverse(),
      runs: page.runs.map(runtimeRunFact),
      beforeItems: page.next,
    };
  }

  async loadOpeningItemId(runId: string, signal?: AbortSignal) {
    const page = await this.runtimeClient().items.list(
      { scope: { type: "run", runId: asRunId(runId) }, includeChildren: false, limit: 1 },
      signal,
    );
    const opening = page.items[0];
    return opening?.type === "userMessage" && opening.inputOrigin === "opening"
      ? opening.id
      : undefined;
  }

  async loadRollbackBoundary(sessionId: string, runId: string) {
    let selected = false;
    for await (const run of this.runtimeClient().runs.list({ sessionId: asSessionId(sessionId) })) {
      if (selected) return { toRunId: run.id };
      selected = run.id === runId;
    }
    return selected ? {} : null;
  }

  async loadSessionUsage(sessionId: string, signal?: AbortSignal) {
    const report = await this.runtimeClient().usage.report(
      { sessionId: asSessionId(sessionId) },
      signal,
    );
    return report.totals;
  }

  async rollbackSession(input: Parameters<AgentRuntimeGateway["rollbackSession"]>[0]) {
    const client = this.runtimeClient();
    const path =
      input.expectedWorkspaceId &&
      (await sessionWorkspace(client, input.expectedWorkspaceId)).root.hostPath;
    if (!path) throw new Error("no workspace selected for rollback");
    return client.sessions.rollback({
      sessionId: asSessionId(input.sessionId),
      expectedLastRootRunId: input.expectedLastRootRunId,
      expectedWorkspacePath: path,
      ...(input.toRunId ? { toRunId: asRunId(input.toRunId) } : {}),
      ...(input.restoreType ? { restoreType: input.restoreType } : {}),
    });
  }

  async prepareSteer(
    sessionId: string,
    historyId: string,
    rootRunId: string,
    input: Parameters<AgentRuntimeGateway["prepareSteer"]>[3],
  ) {
    const client = this.runtimeClient();
    const { run } = await client.runs.get({ sessionId, historyId, runId: rootRunId });
    const { steer } = run.actions;
    if (!steer.allowed || !steer.condition)
      throw new Error(steer.reason ?? "run cannot receive input");
    const command = { sessionId, historyId, rootRunId, condition: steer.condition.token, input };
    return () => client.runs.steer(command);
  }

  isInputReceiptUnknown(error: unknown): boolean {
    return !(error instanceof RpcError) || mutationSettlementIsUnknown(error);
  }

  isRunGone(error: unknown) {
    return (
      isErrorType(error, "run_not_found") ||
      isErrorType(error, "run_finished") ||
      isErrorType(error, "run_waiting") ||
      isErrorType(error, "stale_segment")
    );
  }

  isReplayLost(error: unknown) {
    return isErrorType(error, "cursor_expired") || isErrorType(error, "cursor_invalid");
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
