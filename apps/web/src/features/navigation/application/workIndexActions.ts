import { type AgentAccess, useAgent } from "@/features/agent/public/agent";
import { type ComposerAccess, useComposer } from "@/features/composer/public/composer";
import { type RuntimeAccess, useRuntime } from "@/features/connection/public/runtime";
import {
  type WorkingDirectoryAccess,
  useWorkingDirectory,
} from "@/features/navigation/public/workingDirectory";
import { useWorkspace } from "@/features/workspace/public/workspace";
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
  createSession: () => void;
  chooseSessionFolder: () => void;
  startSessionInFolder: (cwd: string) => void;
  selectSession: (id: string) => void;
  openSettings: (origin: HTMLElement) => void;
}

export function createNewSession(
  agentAccess: AgentAccess,
  composerAccess: ComposerAccess,
  runtimeAccess: RuntimeAccess,
  directoryAccess: WorkingDirectoryAccess,
): void {
  if (!runtimeCommandsAvailable(runtimeAccess)) return;
  void agentAccess.createSession().then((result) => {
    if (result.kind === "needsWorkspace") directoryAccess.open(result.projectId);
    else if (result.kind === "selected") focusComposer(composerAccess);
  });
}

export function useWorkIndexActions(): WorkIndexActions {
  const agentAccess = useAgent();
  const composerAccess = useComposer();
  const workspaceAccess = useWorkspace();
  const runtimeAccess = useRuntime();
  const directoryAccess = useWorkingDirectory();

  const create = useCreateSession();
  const runtimeAvailable = useRuntimeCommandsAvailable();

  return useMemo(
    () => ({
      canCreateSession: runtimeAvailable,
      createSession: () => {
        workspaceAccess.navigation.closeCompactSidebar();
        createNewSession(agentAccess, composerAccess, runtimeAccess, directoryAccess);
      },
      chooseSessionFolder: () => {
        if (!runtimeCommandsAvailable(runtimeAccess)) return;
        workspaceAccess.navigation.closeCompactSidebar();
        directoryAccess.open();
      },
      startSessionInFolder: (cwd) => {
        if (!runtimeCommandsAvailable(runtimeAccess)) return;
        void create({ cwd, beforeSelect: composerAccess.captureUnassignedDraftAdoption() }).then(
          (sessionId) => {
            if (sessionId) focusComposer(composerAccess);
          },
        );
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
    ],
  );
}
