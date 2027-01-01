import { useWorkspace } from "@/features/workspace/public/workspace";
import { Button } from "@flame/ui";
import { settingsPaneForIntent } from "@/features/settings/public/intent";
import { useT } from "@/lib/i18n/index";
import { openWorkspaceSettingsPane } from "@/features/workspace/public/navigation";
import { needsProviderSetup, useProviders } from "@/features/providers/public/queries";

export function ProviderSetupPrompt() {
  const workspaceAccess = useWorkspace();
  const t = useT();
  const { data: providers } = useProviders();
  if (!needsProviderSetup(providers)) return null;

  return (
    <Button
      variant="primary"
      onClick={(event) =>
        openWorkspaceSettingsPane(
          workspaceAccess,
          settingsPaneForIntent("model-providers"),
          event.currentTarget,
        )
      }
    >
      {t("providers.setup.connect")}
    </Button>
  );
}
