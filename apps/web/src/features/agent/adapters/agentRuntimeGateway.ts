import type { ApprovalRuleDecision } from "@/foundation/protocolValues.generated";
import {
  asRunId,
  asSegmentId,
  asSessionId,
  compareRuntimeInstants,
  createMutationSettler,
  isErrorType,
  mutationSettlementIsUnknown,
  RpcError,
  type FlameClient,
  type MutationSettler,
  type Session,
} from "@flame/runtime-client";
import {
  type AgentRuntimeGateway,
  type AgentSessionCreation,
  type AgentOpeningCommand,
  type AgentSteerInput,
  type AgentUnresolvedSteer,
} from "@/features/agent/application/runtimeGateway";
import { type RuntimeAccess } from "@/features/connection/public/runtime";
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
  toAgentSessionSummary,
} from "@/features/agent/adapters/runtimeSessionSummary";

type RuntimeCapabilities = Pick<RuntimeAccess["capabilities"], "hasCapability">;
type CreateSessionMutation = ReturnType<FlameClient["sessions"]["create"]>;

export class RuntimeAgentGateway implements AgentRuntimeGateway {
  constructor(
    private readonly runtimeClient: () => FlameClient,
    private readonly capabilities: RuntimeCapabilities,
    private readonly sharedMaterial: AgentSharedMaterial,
    private readonly commands: AgentCommands,
  ) {}

  #sessionMutations = createMutationSettler();
  createSession(input: Parameters<AgentRuntimeGateway["createSession"]>[0]) {
    const client = this.runtimeClient();
    return this.#observeCreation(this.#sessionMutations, (signal) =>
      client.sessions.create(
        {
          workspace: { path: input.cwd },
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
      return { type: "confirmed", sessionId: session.id };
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
    let latest: Session | undefined;
    for await (const session of this.runtimeClient().sessions.list({ projectId })) {
      if (
        session.workspace.availability === "available" &&
        (!latest || compareRuntimeInstants(session.updatedAt, latest.updatedAt) > 0)
      ) {
        latest = session;
      }
    }
    return latest?.workspace.ref.path;
  }

  async deleteSession(sessionId: string) {
    try {
      await this.runtimeClient().sessions.delete(asSessionId(sessionId));
    } catch (error) {
      if (isErrorType(error, "session_not_found")) return;
      throw error;
    }
  }

  async updateSession({
    sessionId,
    cwd,
    ...patch
  }: Parameters<AgentRuntimeGateway["updateSession"]>[0]) {
    const session = await this.runtimeClient().sessions.update({
      sessionId: asSessionId(sessionId),
      ...patch,
      ...(cwd ? { workspace: { path: cwd } } : {}),
    });
    return toAgentSessionSummary(session);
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
        ...(input.expectedWorkspacePath ? { expectedWorkspacePath: input.expectedWorkspacePath } : {}),
        ...(input.worktree ? { worktree: input.worktree } : {}),
      }),
    );
    return fork.id;
  }

  async loadSessionSnapshot(sessionId: string, signal?: AbortSignal) {
    const client = this.runtimeClient();
    const commandOwner = this.commands.current();
    const sid = asSessionId(sessionId);
    const includeDescendants = this.capabilities.hasCapability("childRuns");
    try {
      // Observe receipts before reading material so the transcript and all Run
      // states reflect one Runtime snapshot taken after those observations.
      const commands = await client.runs.recoverCommands(signal);
      signal?.throwIfAborted();
      const snapshot = await client.sessions.snapshot(
        { sessionId: sid, includeDescendants },
        signal,
      );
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
      items: page.data.map(runtimeItem).reverse(),
      runs: page.runs.map(runtimeRunFact),
      beforeItems: page.nextCursor,
    };
  }

  async loadOpeningItemId(runId: string, signal?: AbortSignal) {
    const page = await this.runtimeClient().items.list(
      { scope: { type: "run", runId: asRunId(runId) }, limit: 1 },
      signal,
    );
    const opening = page.data[0];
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
    const report = await this.runtimeClient().usage.session(asSessionId(sessionId), signal);
    return report.total;
  }

  rollbackSession(input: Parameters<AgentRuntimeGateway["rollbackSession"]>[0]) {
    return this.runtimeClient().sessions.rollback({
      sessionId: asSessionId(input.sessionId),
      expectedLastRootRunId: input.expectedLastRootRunId,
      expectedWorkspacePath: input.expectedWorkspacePath,
      ...(input.toRunId ? { toRunId: asRunId(input.toRunId) } : {}),
      ...(input.restoreType ? { restoreType: input.restoreType } : {}),
    });
  }

  steerRun(
    runId: string,
    segmentId: string,
    input: Parameters<AgentRuntimeGateway["steerRun"]>[2],
  ) {
    return this.runtimeClient().runs.steer(
      asRunId(runId),
      asSegmentId(segmentId),
      input,
    );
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
    return isErrorType(error, "replay_unavailable") || isErrorType(error, "replay_cursor_invalid");
  }

  async setApprovalMode(mode: Parameters<AgentRuntimeGateway["setApprovalMode"]>[0]) {
    return this.runtimeClient().approval.setMode(mode);
  }

  async setPlanMode(sessionId: string, enabled: boolean) {
    await this.runtimeClient().approval.setPlanMode(asSessionId(sessionId), enabled);
  }

  async forgetApprovalRule(id: string, expectedDecision: ApprovalRuleDecision) {
    await this.runtimeClient().approval.forgetRule({ id, expectedDecision });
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
