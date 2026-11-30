import { type WorkspaceNavigationPort } from "@/features/workspace/application/navigationState";
import { type LocalWorkspace } from "@/features/workspace/application/localWorkspace";
import { type WorkspaceErrorClassifier } from "@/features/workspace/application/fileRead";
import { type TaskWorktreeCommandAccess } from "@/features/workspace/application/taskWorktreeCommands";
import { type FlameClient } from "@flame/runtime-client";
export interface WorkspaceAccess {
  readonly navigation: WorkspaceNavigationPort;
  readonly local: LocalWorkspace;
  readonly errors: WorkspaceErrorClassifier;
  readonly taskWorktreeCommands: TaskWorktreeCommandAccess;
  taskWorktrees(): Pick<FlameClient["workspaces"]["tasks"], "list" | "preview">;
}
