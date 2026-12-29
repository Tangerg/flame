import type { WorkspaceAccess } from "./workspace";
import { openWorkspaceView } from "@/features/workspace/application/navigation";

export { openWorkspaceClientDiagnostics } from "@/features/workspace/application/navigation";

export function openSettingsView(workspaceAccess: WorkspaceAccess, origin: HTMLElement): void {
  openWorkspaceView(workspaceAccess, "settings", origin);
}
