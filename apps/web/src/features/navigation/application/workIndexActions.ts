import { flushSync } from "react-dom";
import { useMemo } from "react";
import { type AgentAccess, useAgent } from "@/features/agent/public/agent";
import {
  sessionPlace,
  type AgentSessionSummary,
  type SessionFolder,
} from "@/features/agent/public/session";
import { type ComposerAccess, useComposer } from "@/features/composer/public/composer";
import { focusComposer } from "@/features/composer/public/focus";
import { useWorkingDirectory } from "@/features/navigation/public/workingDirectory";
import { useShownProjectHome } from "@/features/projects/public/projects";
import { openSettingsView } from "@/features/workspace/public/deeplinks";
import { useWorkspace, type WorkspaceAccess } from "@/features/workspace/public/workspace";
import { useT } from "@/lib/i18n/index";

export interface WorkIndexActions {
  startSession: (projectId?: string) => void;
  startSessionInFolder: (folder: SessionFolder, projectId?: string) => void;
  /** In the same place and with the same model. */
  startSessionLike: (session: AgentSessionSummary) => void;
  addFolder: () => void;
  selectSession: (id: string) => void;
  openSettings: (origin: HTMLElement) => void;
}

/** Turns to an empty page and its composer. What was typed there before is still there. */
export function startNewSession(
  agent: AgentAccess,
  composer: ComposerAccess,
  { navigation }: WorkspaceAccess,
  draft?: Parameters<AgentAccess["startDraft"]>[0],
): void {
  navigation.closeCompactSidebar();
  // The editor can only take the focus once its page is shown.
  flushSync(() => agent.startDraft(draft));
  focusComposer(composer);
}

export function useWorkIndexActions(): WorkIndexActions {
  const t = useT();
  const agent = useAgent();
  const composer = useComposer();
  const workspace = useWorkspace();
  const directory = useWorkingDirectory();
  const shownProjectId = useShownProjectHome();
  const setModel = composer.useSetUnassignedModel();

  return useMemo(() => {
    const start = startNewSession.bind(undefined, agent, composer, workspace);
    return {
      startSession: (projectId = shownProjectId) => start({ projectId }),
      startSessionInFolder: (folder, projectId) => start({ place: { folder, projectId } }),
      startSessionLike: (session) => {
        start({ place: sessionPlace(session) });
        if (session.defaults?.model) setModel(session.defaults.model);
      },
      addFolder: () =>
        directory.choose({
          confirmLabel: t("session.directory.use"),
          chosen: (folder) => start({ place: { folder } }),
        }),
      selectSession: (id) => {
        workspace.navigation.closeCompactSidebar();
        agent.selectAgentSession(id);
      },
      openSettings: (origin) => {
        openSettingsView(workspace, origin);
      },
    };
  }, [t, agent, composer, workspace, directory, shownProjectId, setModel]);
}
