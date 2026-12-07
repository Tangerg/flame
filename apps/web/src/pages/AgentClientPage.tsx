import { AgentAppShell } from "@/ui/agent/index";
import { useT } from "@/lib/i18n/index";
import { Slot } from "@/extensions/host/Slot";
import {
  useActiveWorkspaceViewId,
  WORKSPACE_SETTINGS_VIEW,
} from "@/features/workspace/public/navigation";
import { useSidebarDrawer, useSidebarLayout } from "@/features/workspace/public/sidebarDrawer";
import { useActiveSessionId } from "@/features/agent/public/session";
import { TranscriptReaderProvider } from "@/ui/agent/transcript-reader";

export function AgentClientPage() {
  const t = useT();
  const drawer = useSidebarDrawer();
  const { layout, save } = useSidebarLayout();
  const activeViewId = useActiveWorkspaceViewId();
  const sessionId = useActiveSessionId();

  return (
    <TranscriptReaderProvider sessionId={sessionId}>
      <AgentAppShell
        sidebarLabel={t("shell.region.workIndex")}
        sidebarResizeLabel={t("sidebar.action.resize")}
        sidebarOpen={!drawer.collapsed}
        compactSidebar={drawer.compact}
        sidebarCovered={activeViewId === WORKSPACE_SETTINGS_VIEW}
        sidebarLayout={layout}
        onLayoutChanged={save}
        onSidebarChange={drawer.setOpen}
        sidebarExpandLabel={t("sidebar.action.expand")}
        sidebarCollapseLabel={t("sidebar.action.collapse")}
        sidebar={<Slot name="app.sidebar" />}
        main={<Slot name="app.main" />}
        overlay={<Slot name="app.overlay" />}
      />
    </TranscriptReaderProvider>
  );
}
