import { type WorkspaceAccess } from "@/features/workspace/public/workspace";
import { createRef, type RefObject } from "react";
import { ChatPanel, type ChatPanelHandle } from "@/features/shell/workbench/panel/ChatPanel";
import { useWarmMarkdownRenderer } from "@/features/chat/public/message/rendering";
import { SettingsPage } from "@/features/settings/public/SettingsPage";
import { SidebarPanel } from "@/features/sidebar/public/SidebarPanel";
import {
  useActiveSessionId,
  useObserveActiveSession,
  useReconcilePersistedAgentSessions,
} from "@/features/agent/public/session";
import { contributeLayout } from "@/extensions/contributeHelpers";
import { definePlugin } from "@/extensions/definePlugin";
import { COMMAND } from "@/features/command/public/commands";
import { WORKSPACE_VIEW } from "@/features/workspace/public/views";
import { WORKSPACE_SETTINGS_VIEW, openWorkspaceView } from "@/features/workspace/public/navigation";
import { TranscriptReaderProvider } from "@/ui/agent/transcript-reader";
import { HistoryLoadingProvider } from "./panel/historyLoading";
import { TASK_OVERVIEW_ID, TaskOverview } from "./panel/TaskOverview";

function WorkbenchChat({ panel }: { panel: RefObject<ChatPanelHandle | null> }) {
  useWarmMarkdownRenderer();
  useReconcilePersistedAgentSessions();
  useObserveActiveSession();
  const sessionId = useActiveSessionId();
  return (
    <TranscriptReaderProvider sessionId={sessionId}>
      <HistoryLoadingProvider sessionId={sessionId}>
        <ChatPanel ref={panel} />
      </HistoryLoadingProvider>
    </TranscriptReaderProvider>
  );
}

function WorkbenchSidebar() {
  return <SidebarPanel />;
}

export const workbenchChat = definePlugin({
  name: "flame.builtin.workbench-chat",
  setup(ctx) {
    const panel = createRef<ChatPanelHandle>();
    function InstalledWorkbenchChat() {
      return <WorkbenchChat panel={panel} />;
    }
    contributeLayout(ctx.contributions, "app.main", {
      id: "chat",
      order: 0,
      component: InstalledWorkbenchChat,
    });
    ctx.contributions.add(WORKSPACE_VIEW, {
      id: TASK_OVERVIEW_ID,
      title: "taskOverview.title",
      order: 0,
      dock: { defaultPlacement: "dock", group: "session" },
      component: TaskOverview,
    });
    ctx.contributions.add(COMMAND, {
      id: "composer.focus",
      label: "command.focusComposer",
      combo: "Mod+L",
      run: () => panel.current?.focusComposer(),
    });
  },
});

export const workbenchSidebar = definePlugin({
  name: "flame.builtin.workbench-sidebar",
  setup(ctx) {
    contributeLayout(ctx.contributions, "app.sidebar", {
      id: "sidebar",
      order: 0,
      component: WorkbenchSidebar,
    });
  },
});

export const workbenchSettings = (workspaceAccess: WorkspaceAccess) =>
  definePlugin({
    name: "flame.builtin.workbench-settings",
    setup(ctx) {
      ctx.contributions.add(WORKSPACE_VIEW, {
        id: WORKSPACE_SETTINGS_VIEW,
        title: "settings.title",
        order: 200,
        component: SettingsPage,
      });
      ctx.contributions.add(COMMAND, {
        id: "settings.open",
        label: "settings.title",
        combo: "Mod+,",
        run: () => openWorkspaceView(workspaceAccess, WORKSPACE_SETTINGS_VIEW),
      });
    },
  });
