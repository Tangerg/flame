import { SessionWorkbenchShell } from "@/features/shell/public/SessionWorkbenchShell";
import { useT } from "@/lib/i18n/index";
import { Slot } from "@/extensions/host/Slot";
import {
  useActiveWorkspaceViewId,
  WORKSPACE_SETTINGS_VIEW,
} from "@/features/workspace/public/navigation";

export function AgentClientPage() {
  const t = useT();
  const activeViewId = useActiveWorkspaceViewId();

  return (
    <SessionWorkbenchShell
      sidebarLabel={t("shell.region.workIndex")}
      sidebarResizeLabel={t("sidebar.action.resize")}
      sidebarCovered={activeViewId === WORKSPACE_SETTINGS_VIEW}
      sidebarExpandLabel={t("sidebar.action.expand")}
      sidebarCollapseLabel={t("sidebar.action.collapse")}
      sidebar={<Slot name="app.sidebar" />}
      main={<Slot name="app.main" />}
      overlay={<Slot name="app.overlay" />}
    />
  );
}
