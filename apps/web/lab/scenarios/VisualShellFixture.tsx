import { useT } from "@/lib/i18n/index";
import { Slot } from "@/extensions/host/Slot";
import { SidebarPanel } from "@/features/sidebar/public/SidebarPanel";
import { SessionWorkbenchShell } from "@/features/shell/public/SessionWorkbenchShell";
import { AgentContentCard, AgentSurfaceHeader } from "@/ui/agent/index";

export function VisualShellFixture() {
  const t = useT();
  return (
    <SessionWorkbenchShell
      sidebarLabel={t("shell.region.workIndex")}
      sidebarResizeLabel={t("sidebar.action.resize")}
      sidebarExpandLabel={t("sidebar.action.expand")}
      sidebarCollapseLabel={t("sidebar.action.collapse")}
      sidebar={<SidebarPanel />}
      main={
        <AgentContentCard label="Shell and Work Index visual fixture">
          <AgentSurfaceHeader corner="window" />
        </AgentContentCard>
      }
      overlay={<Slot name="app.overlay" />}
    />
  );
}
