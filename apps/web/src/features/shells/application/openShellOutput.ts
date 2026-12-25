import type { WorkspaceAccess } from "@/features/workspace/public/workspace";
import type { SessionShell } from "./sessionShells";
import { SHELL_OUTPUT_VIEW } from "./shellsAccess";

export function openShellOutput(
  workspace: WorkspaceAccess,
  shell: Pick<SessionShell, "id">,
  origin?: HTMLElement,
): void {
  workspace.navigation.openView(SHELL_OUTPUT_VIEW, { target: shell.id, origin });
}
