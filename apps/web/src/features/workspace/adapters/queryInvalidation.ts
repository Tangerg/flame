import { type AgentAccess } from "@/features/agent/public/agent";
import { queryClient, replaceCachedRead } from "@/lib/queryClient";
import { invalidateAgentSessions } from "@/features/agent/public/session";
import { PENDING_RUN_INPUTS_KEY } from "@/features/agent/public/run";

import {
  APPROVAL_MODE_KEY,
  APPROVAL_RULES_KEY,
  SESSION_APPROVAL_MODE_KEY,
} from "@/features/agent/public/approvalPolicy";
import { MODELS_KEY, PROVIDERS_KEY } from "@/features/providers/public/queries";
import { PROJECTS_KEY } from "@/features/projects/public/projects";
import { SESSION_SHELLS_KEY } from "@/features/shells/public/shells";
import {
  WORKSPACE_CHECKOUT_KEY,
  WORKSPACE_FILES_CHANGED_KEY,
  WORKSPACE_FOLDERS_KEY,
  WORKSPACE_LIST_FILES_KEY,
  WORKSPACE_READ_FILE_KEY,
} from "@/features/workspace/public/queries";
import {
  workspaceInvalidations,
  workspaceQueryAffected,
  type WorkspaceInvalidationEvent,
  type WorkspaceInvalidationTarget,
} from "@/features/workspace/domain/eventInvalidation";
const QUERY_KEYS: Record<
  Exclude<WorkspaceInvalidationTarget, "agentSessionProjection" | "sessions">,
  string
> = {
  approvalMode: APPROVAL_MODE_KEY,
  approvalRules: APPROVAL_RULES_KEY,
  checkout: WORKSPACE_CHECKOUT_KEY,
  fileList: WORKSPACE_LIST_FILES_KEY,
  fileRead: WORKSPACE_READ_FILE_KEY,
  filesChanged: WORKSPACE_FILES_CHANGED_KEY,
  folders: WORKSPACE_FOLDERS_KEY,
  models: MODELS_KEY,
  pendingRunInputs: PENDING_RUN_INPUTS_KEY,
  projects: PROJECTS_KEY,
  providers: PROVIDERS_KEY,
  sessionApprovalMode: SESSION_APPROVAL_MODE_KEY,
  sessionShells: SESSION_SHELLS_KEY,
};

function invalidateWorkspaceTargets(
  agentAccess: AgentAccess,
  targets: WorkspaceInvalidationTarget[],
  event: WorkspaceInvalidationEvent,
): void {
  if (targets.includes("agentSessionProjection")) {
    agentAccess.synchronizeMountedAgentSessions({
      sessionIds: event.sessionIds,
      ownership: "after-live",
    });
  }
  for (const target of targets) {
    if (target === "agentSessionProjection") {
      continue;
    }
    if (target === "sessions") {
      invalidateAgentSessions(event.sessionIds);
      continue;
    }
    const predicate = (query: { queryKey: readonly unknown[] }) =>
      workspaceQueryAffected(
        target,
        query.queryKey[1] as Parameters<typeof workspaceQueryAffected>[1],
        event,
      );
    void replaceCachedRead({ queryKey: [QUERY_KEYS[target]], predicate });
  }
}

export function invalidateWorkspaceEvent(
  agentAccess: AgentAccess,
  ev: WorkspaceInvalidationEvent,
): void {
  invalidateWorkspaceTargets(agentAccess, workspaceInvalidations(ev), ev);
}

export function retireWorkspaceReadModels(agentAccess: AgentAccess): void {
  agentAccess.synchronizeMountedAgentSessions({ ownership: "retire-live" });
  void queryClient.cancelQueries();
}

export function replaceWorkspaceServerScope(agentAccess: AgentAccess): void {
  agentAccess.synchronizeMountedAgentSessions({ ownership: "replace-server" });
  void queryClient.resetQueries();
}

export function replaceWorkspaceReadModels(agentAccess: AgentAccess): void {
  agentAccess.synchronizeMountedAgentSessions({ ownership: "replace-live" });
  void replaceCachedRead();
}
