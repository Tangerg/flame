import { Refresh } from "@flame/icons/react";
import { useSyncExternalStore } from "react";
import type { InstalledPluginsOwner } from "@/features/plugins/adapters/installedPlugins";
import { useReloadIsSaid } from "@/features/plugins/public/reloadMessage";
import { useT } from "@/lib/i18n/index";
import { NoticeTray } from "@flame/ui";

export function RealmReloadNotice({
  owner,
}: {
  owner: Pick<
    InstalledPluginsOwner,
    "reload" | "reloadRequired" | "report" | "subscribeReloadRequired"
  >;
}) {
  const t = useT();
  const required = useSyncExternalStore(owner.subscribeReloadRequired, owner.reloadRequired);
  const isSaid = useReloadIsSaid();
  return (
    <NoticeTray.Item
      shown={required && !isSaid}
      icon={Refresh}
      action={{
        label: t("window.reload"),
        onClick: () => void owner.reload().catch(owner.report),
      }}
    >
      {t("window.reload.panels")}
    </NoticeTray.Item>
  );
}
