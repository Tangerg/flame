import { type AgentAccess, useAgent } from "@/features/agent/public/agent";
import { type ComposerAccess, useComposer } from "@/features/composer/public/composer";
import { type RuntimeAccess, useRuntime } from "@/features/connection/public/runtime";
import {
  type WorkingDirectoryAccess,
  useWorkingDirectory,
} from "@/features/navigation/public/workingDirectory";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { useShownProjectHome } from "@/features/projects/public/projects";
import { useMemo } from "react";
import { useCreateSession } from "@/features/agent/public/session";
import { focusComposer } from "@/features/composer/public/focus";
import { openSettingsView } from "@/features/workspace/public/deeplinks";
import {
  runtimeCommandsAvailable,
  useRuntimeCommandsAvailable,
} from "@/features/connection/public/serviceStatus";

export interface WorkIndexActions {
  canCreateSession: boolean;
  createSession: (projectId?: string) => void;
  chooseSessionFolder: () => void;
  startSessionInFolder: (folder: { workspaceId: string; projectId?: string }) => void;
  selectSession: (id: string) => void;
  openSettings: (origin: HTMLElement) => void;
}

export function createNewSession(
  agentAccess: AgentAccess,
  composerAccess: ComposerAccess,
  runtimeAccess: RuntimeAccess,
  directoryAccess: WorkingDirectoryAccess,
  projectId?: string,
): void {
  if (!runtimeCommandsAvailable(runtimeAccess)) return;
  const beforeSelect = projectId ? composerAccess.captureUnassignedDraftAdoption() : undefined;
  void agentAccess.createSession({ projectId, beforeSelect }).then((result) => {
    if (result.kind === "needsWorkspace")
      directoryAccess.open({ kind: "create", projectId: result.projectId });
    else if (result.kind === "selected") focusComposer(composerAccess);
  });
}

export function useWorkIndexActions(): WorkIndexActions {
  const agentAccess = useAgent();
  const composerAccess = useComposer();
  const workspaceAccess = useWorkspace();
  const runtimeAccess = useRuntime();
  const directoryAccess = useWorkingDirectory();
  const shownProjectId = useShownProjectHome();

  const create = useCreateSession();
  const runtimeAvailable = useRuntimeCommandsAvailable();

  return useMemo(
    () => ({
      canCreateSession: runtimeAvailable,
      createSession: (projectId = shownProjectId) => {
        workspaceAccess.navigation.closeCompactSidebar();
        createNewSession(agentAccess, composerAccess, runtimeAccess, directoryAccess, projectId);
      },
      chooseSessionFolder: () => {
        if (!runtimeCommandsAvailable(runtimeAccess)) return;
        workspaceAccess.navigation.closeCompactSidebar();
        directoryAccess.open();
      },
      startSessionInFolder: ({ workspaceId, projectId }) => {
        if (!runtimeCommandsAvailable(runtimeAccess)) return;
        void create({
          workspaceId,
          projectId,
          beforeSelect: composerAccess.captureUnassignedDraftAdoption(),
        }).then((sessionId) => {
          if (sessionId) focusComposer(composerAccess);
        });
      },
      selectSession: (id) => {
        workspaceAccess.navigation.closeCompactSidebar();
        agentAccess.selectAgentSession(id);
      },
      openSettings: (origin) => {
        openSettingsView(workspaceAccess, origin);
      },
    }),
    [
      create,
      runtimeAvailable,
      agentAccess,
      composerAccess,
      workspaceAccess,
      runtimeAccess,
      directoryAccess,
      shownProjectId,
    ],
  );
}
