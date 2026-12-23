import { isErrorType } from "@flame/runtime-client";
import { type AgentDependencies } from "@/features/agent/application/agentDependencies";
import { t } from "@/lib/i18n/index";
import { tupleKey } from "@/lib/tupleKey";
import {
  type AgentSessionCreation,
  type AgentRuntimeGateway,
} from "@/features/agent/application/runtimeGateway";
import { reportSessionError } from "@/features/agent/application/session/reportSessionError";
import { type AgentCommandOwner } from "@/features/agent/application/agentCommandOwner";
import { isEmptySession } from "@/features/agent/application/session/sessionAccess";
interface SessionSelection {
  beforeSelect?(sessionId: string): void;
  afterSelect?(sessionId: string): void;
}
export type CreateSessionOptions = Parameters<AgentRuntimeGateway["createSession"]>[0] &
  SessionSelection & {
    failureTarget?: "notification" | "caller";
  };

function observeSessionCreation(
  agentAccess: AgentDependencies,
  owner: AgentCommandOwner,
  key: string | null,
  observe: () => Promise<AgentSessionCreation>,
  selection: SessionSelection,
  failureTarget: CreateSessionOptions["failureTarget"] = "notification",
): Promise<string | null> {
  return owner
    .runSessionCreate(key, async () => {
      const outcome = await owner.run(observe);
      owner.assertCurrent();
      if (outcome.type === "confirmed") {
        selection.beforeSelect?.(outcome.sessionId);
        agentAccess.state.selectSession(outcome.sessionId);
        selection.afterSelect?.(outcome.sessionId);
        return outcome.sessionId;
      }
      agentAccess.notifications.show({
        level: "error",
        message: t("agent.command.unknown"),
        description: outcome.idempotencyKey,
        lifetime: "persistent",
        action: {
          label: t("agent.command.retry"),
          run: () => {
            if (!owner.isCurrent()) return;
            const recovery = tupleKey("recovery", outcome.idempotencyKey);
            void observeSessionCreation(agentAccess, owner, recovery, outcome.retry, selection);
          },
        },
      });
      return null;
    })
    .catch((error: unknown) => {
      if (!owner.isCurrent()) return null;
      if (failureTarget === "caller") throw error;
      reportSessionError(agentAccess.notifications, "create", error);
      return null;
    });
}

export function createSessionInWorkspace(
  agentAccess: AgentDependencies,
  { beforeSelect, afterSelect, failureTarget, ...opts }: CreateSessionOptions,
): Promise<string | null> {
  if ((opts.workspaceId ?? opts.cwd).trim() === "") return Promise.resolve(null);
  const owner = agentAccess.commands.current();
  // Restoring a specific message must not share a destination with an
  // unrelated blank session requested in the same workspace.
  const key = afterSelect
    ? null
    : tupleKey("create", opts.workspaceId ?? "", opts.cwd ?? "", opts.projectId ?? "");
  return observeSessionCreation(
    agentAccess,
    owner,
    key,
    () => agentAccess.runtime.createSession(opts),
    { beforeSelect, afterSelect },
    failureTarget,
  );
}

type CreateSessionResult =
  | { kind: "selected"; sessionId: string }
  | { kind: "needsWorkspace"; projectId?: string }
  | { kind: "notSelected" };

export async function createSession(
  agentAccess: AgentDependencies,
  target: Pick<CreateSessionOptions, "projectId" | "model" | "beforeSelect"> = {},
): Promise<CreateSessionResult> {
  const sessionId = agentAccess.state.getActiveSessionId();
  if (!sessionId && !target.projectId) return { kind: "needsWorkspace" };
  const owner = agentAccess.commands.current();
  let projectId = target.projectId;
  try {
    let workspaceId: string | undefined;
    if (projectId) {
      const requested = projectId;
      workspaceId = await owner.run(() => agentAccess.runtime.loadProjectWorkspaceId(requested));
      owner.assertCurrent();
      if (agentAccess.state.getActiveSessionId() !== sessionId) return { kind: "notSelected" };
    } else {
      const active = await owner.run(() => agentAccess.runtime.loadSessionSummary(sessionId));
      owner.assertCurrent();
      if (agentAccess.state.getActiveSessionId() !== sessionId) return { kind: "notSelected" };
      projectId = active?.projectId;
      if (active?.workspace.availability === "available") {
        workspaceId = active.workspace.id;
        if (isEmptySession(agentAccess.view.getSession(sessionId))) {
          return { kind: "selected", sessionId };
        }
      }
    }

    if (!workspaceId) return { kind: "needsWorkspace", projectId };
    const created = await createSessionInWorkspace(agentAccess, {
      workspaceId,
      projectId,
      model: target.model,
      beforeSelect: target.beforeSelect,
      failureTarget: "caller",
    });
    return created ? { kind: "selected", sessionId: created } : { kind: "notSelected" };
  } catch (error) {
    if (!owner.isCurrent() || agentAccess.state.getActiveSessionId() !== sessionId) {
      return { kind: "notSelected" };
    }
    if (isErrorType(error, "workspace_unavailable")) return { kind: "needsWorkspace", projectId };
    reportSessionError(agentAccess.notifications, "create", error);
    return { kind: "notSelected" };
  }
}
