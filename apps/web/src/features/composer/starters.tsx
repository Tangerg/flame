import { Dropdown, Header } from "@flame/ui";
import { Icon } from "@/ui/icons/index";
import { labelText, useT } from "@/lib/i18n/index";
import { useSlashCommandStarters } from "@/features/composer/public/extensionPoints";
import { use } from "react";
import { ComposerCapabilities } from "@/features/composer/ui/composerCapabilities";
import { resolvedWorkspaceId, useActiveSessionWorkspace } from "@/features/agent/public/session";
import { useRuntimeCommandsAvailable } from "@/features/connection/public/serviceStatus";
import { needsProviderSetup, useProviders } from "@/features/providers/public/queries";
import { useWorkspaceListFiles } from "@/features/workspace/public/queries";

export function StarterItems({
  onCommand,
  onReference,
}: {
  onCommand: (command: string) => void;
  onReference: (prompt: string) => void;
}) {
  const t = useT();
  const starters = useSlashCommandStarters();
  const { agentCanSend } = use(ComposerCapabilities);
  const runtimeAvailable = useRuntimeCommandsAvailable();
  const { data: providers } = useProviders();
  const available = agentCanSend && runtimeAvailable && !needsProviderSetup(providers);
  const workspaceId = resolvedWorkspaceId(useActiveSessionWorkspace());
  const listing = useWorkspaceListFiles(
    available && workspaceId ? { workspaceId, limit: 32 } : undefined,
  );
  const files = listing.isSuccess ? listing.data.items.filter(({ kind }) => kind === "file") : [];
  const material = files.some(({ name }) => /\.(csv|tsv)$/i.test(name))
    ? "compare"
    : files.some(({ name }) => /\.(md|txt)$/i.test(name))
      ? "verify"
      : undefined;
  if (!available || (!material && starters.length === 0)) return null;

  return (
    <Dropdown.Section>
      <Header>{t("composer.starters")}</Header>
      {material && (
        <Dropdown.Item onClick={() => onReference(t(`composer.starters.${material}.prompt`))}>
          <Icon name={material === "compare" ? "file-spreadsheet" : "file-text"} size="md" />
          <span>{t(`composer.starters.${material}`)}</span>
        </Dropdown.Item>
      )}
      {starters.slice(0, 2).map(({ command, description }) => (
        <Dropdown.Item key={command} onClick={() => onCommand(command)}>
          <Icon name="command" size="md" />
          <span>{labelText(description, t)}</span>
        </Dropdown.Item>
      ))}
    </Dropdown.Section>
  );
}
