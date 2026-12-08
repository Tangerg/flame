import { useSyncExternalStore } from "react";
import { Refresh } from "@flame/icons/react";
import { type InstalledPluginsOwner } from "@/features/plugins/adapters/installedPlugins";
import { useT } from "@/lib/i18n/index";
import { Alert, Icon, Button } from "@flame/ui";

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
  if (!required) return null;
  return (
    <div data-slot="realm-reload-notice">
      <Alert status="warning">
        <Alert.Indicator>
          <Icon glyph={Refresh} size="md" />
        </Alert.Indicator>
        <Alert.Content>
          <Alert.Description>{t("packages.reloadRequired")}</Alert.Description>
        </Alert.Content>
        <Button
          size="sm"
          variant="tertiary"
          onClick={() => void owner.reload().catch((error: unknown) => owner.report(error))}
        >
          {t("packages.module.reload")}
        </Button>
      </Alert>
    </div>
  );
}
