import { isErrorType } from "@flame/runtime-client";
import { type AgentDependencies } from "@/features/agent/application/agentDependencies";
import { t } from "@/lib/i18n/index";
import { tupleKey } from "@/lib/tupleKey";
import { invalidateAgentSessions } from "@/features/agent/application/session/sessionQueries";
import { type AgentSessionCreation } from "@/features/agent/application/runtimeGateway";
import { reportSessionError } from "@/features/agent/application/session/reportSessionError";
import { type AgentCommandOwner } from "@/features/agent/application/agentCommandOwner";
export interface CreateSessionOptions {
  cwd: string;
  projectId?: string;
  beforeSelect?(sessionId: string): void;
  failureTarget?: "notification" | "caller";
}

function observeSessionCreation(
  agentAccess: AgentDependencies,
  owner: AgentCommandOwner,
  key: string,
  observe: () => Promise<AgentSessionCreation>,
  beforeSelect?: CreateSessionOptions["beforeSelect"],
  failureTarget: CreateSessionOptions["failureTarget"] = "notification",
): Promise<string | null> {
  return owner
    .runSessionCreate(key, async () => {
      const outcome = await owner.settle(observe());
      owner.assertCurrent();
      if (outcome.type === "confirmed") {
        beforeSelect?.(outcome.sessionId);
        agentAccess.state.selectSession(outcome.sessionId);
        invalidateAgentSessions([outcome.sessionId]);
        return outcome.sessionId;
      }
      invalidateAgentSessions();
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
            void observeSessionCreation(agentAccess, owner, recovery, outcome.retry, beforeSelect);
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
  { beforeSelect, failureTarget, ...opts }: CreateSessionOptions,
): Promise<string | null> {
  if (opts.cwd.trim() === "") return Promise.resolve(null);
  const owner = agentAccess.commands.current();
  const key = tupleKey("create", opts.cwd, opts.projectId ?? "");
  return observeSessionCreation(
    agentAccess,
    owner,
    key,
    () => agentAccess.runtime.createSession(opts),
    beforeSelect,
    failureTarget,
  );
}

type CreateSessionResult =
  | { kind: "selected"; sessionId: string }
  | { kind: "needsWorkspace"; projectId?: string }
  | { kind: "notSelected" };

export async function createSession(
  agentAccess: AgentDependencies,
  target: Pick<CreateSessionOptions, "projectId" | "beforeSelect"> = {},
): Promise<CreateSessionResult> {
  const sessionId = agentAccess.state.getActiveSessionId();
  if (!sessionId && !target.projectId) return { kind: "needsWorkspace" };
  const owner = agentAccess.commands.current();
  let projectId = target.projectId;
  try {
    let cwd: string | undefined;
    if (projectId) {
      cwd = await owner.settle(agentAccess.runtime.loadProjectWorkspace(projectId));
      owner.assertCurrent();
      if (agentAccess.state.getActiveSessionId() !== sessionId) return { kind: "notSelected" };
    } else {
      const active = await owner.settle(agentAccess.runtime.loadSessionSummary(sessionId));
      owner.assertCurrent();
      if (agentAccess.state.getActiveSessionId() !== sessionId) return { kind: "notSelected" };
      projectId = active?.projectId;
      if (active?.workspace.availability === "available") {
        cwd = active.workspace.path;
        const current = agentAccess.view.getSession(sessionId);
        if (
          current?.hasAuthoritativeSnapshot &&
          current.openingCommands.length === 0 &&
          current.view.messages.length === 0 &&
          current.view.runsById.size === 0
        ) {
          return { kind: "selected", sessionId };
        }
      }
    }

    if (!cwd) return { kind: "needsWorkspace", projectId };
    const created = await createSessionInWorkspace(agentAccess, {
      cwd,
      projectId,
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
