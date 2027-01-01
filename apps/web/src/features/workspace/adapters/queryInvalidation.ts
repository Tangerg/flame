import type { AgentAccess } from "@/features/agent/public/agent";
import type { CatalogChange } from "@/extensions/catalogs";
import { refreshChangedData } from "@/extensions/dataQuery";
import { queryClient, replaceCachedRead } from "@/lib/queryClient";

export function refreshWorkspaceReadModels(agentAccess: AgentAccess, change: CatalogChange): void {
  agentAccess.refreshChangedSessions(change);
  refreshChangedData(change);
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
