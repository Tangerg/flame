import { Dropdown, InsertMenu } from "@flame/ui";
import { iconGlyph } from "@/ui/icons/index";
import { useComposer } from "@/features/composer/public/composer";
import { labelText, useT } from "@/lib/i18n/index";
import { useSlashCommandStarters } from "@/features/composer/public/extensionPoints";
import { use } from "react";
import { ComposerCapabilities } from "@/features/composer/ui/composerCapabilities";
import { resolvedWorkspaceId, useActiveSessionWorkspace } from "@/features/agent/public/session";
import { needsProviderSetup, useProviders } from "@/features/providers/public/queries";
import { useWorkspaceListFiles } from "@/features/workspace/public/queries";

export function StarterItems() {
  const composer = useComposer();
  const t = useT();
  const starters = useSlashCommandStarters();
  const { readiness } = use(ComposerCapabilities);
  const { data: providers } = useProviders();
  const available = readiness === "ready" && !needsProviderSetup(providers);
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
      <Dropdown.Header>{t("composer.starters")}</Dropdown.Header>
      {material && (
        <InsertMenu.Item
          label={t(`composer.starters.${material}`)}
          icon={iconGlyph(material === "compare" ? "file-spreadsheet" : "file-text")}
          capture={() =>
            composer.captureInsertion({
              kind: "reference",
              prefix: t(`composer.starters.${material}.prompt`),
            })
          }
        />
      )}
      {starters.slice(0, 2).map(({ command, description }) => (
        <InsertMenu.Item
          key={command}
          label={labelText(description, t)}
          icon={iconGlyph("command")}
          capture={() => composer.captureInsertion({ kind: "command", command })}
        />
      ))}
    </Dropdown.Section>
  );
}
