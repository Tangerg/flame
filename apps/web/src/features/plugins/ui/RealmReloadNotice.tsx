import { Refresh } from "@flame/icons/react";
import { NoticeTray } from "@flame/ui";
import { useInstalledPlugins } from "@/features/plugins/application/installedPluginsContext";
import { useReloadIsSaid } from "@/features/plugins/public/reloadMessage";
import { useT } from "@/lib/i18n/index";

export function RealmReloadNotice() {
  const t = useT();
  const reload = useInstalledPlugins().useReload();
  const isSaid = useReloadIsSaid();
  return (
    <NoticeTray.Item
      shown={!!reload && !isSaid}
      icon={Refresh}
      action={{ label: t("window.reload"), onClick: () => reload?.() }}
    >
      {t("window.reload.panels")}
    </NoticeTray.Item>
  );
}
