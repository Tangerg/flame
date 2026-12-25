import { useSyncExternalStore } from "react";
import { type InstalledPluginsOwner } from "@/features/plugins/adapters/installedPlugins";
import { useT } from "@/lib/i18n/index";
import { AgentTrayNotice } from "@/ui/agent/index";
import { Icon } from "@/ui/index";
import { Button } from "@flame/ui";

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
  return (
    <div data-slot="realm-reload-notice">
      <AgentTrayNotice
        shown={required}
        mark={<Icon name="refresh" size="sm" />}
        action={
          <Button size="sm" variant="ghost" onClick={() => void owner.reload().catch(owner.report)}>
            {t("window.reload")}
          </Button>
        }
      >
        {t("window.reload.panels")}
      </AgentTrayNotice>
    </div>
  );
}
