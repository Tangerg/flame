import * as stylex from "@stylexjs/stylex";
import { Button } from "@flame/ui";
import { space } from "@flame/ui/tokens.stylex";
import { labelText, useT } from "@/lib/i18n/index";
import { contributeLayout } from "@/extensions/contributeHelpers";
import { definePlugin } from "@/extensions/definePlugin";
import { useComposer } from "@/features/composer/public/composer";
import { startComposerFileReference, startComposerSlashCommand } from "@/features/composer/public/draft";
import { useSlashCommandStarters } from "@/features/composer/public/extensionPoints";
import { focusComposer } from "@/features/composer/public/focus";
import { useCanSendToAgent } from "@/features/agent/public/input";
import { resolvedWorkspaceCwd, useActiveSessionWorkspace } from "@/features/agent/public/session";
import { useRuntimeCommandsAvailable } from "@/features/connection/public/serviceStatus";
import { needsProviderSetup, useProviders } from "@/features/providers/public/queries";
import { useWorkspaceListFiles } from "@/features/workspace/public/queries";

const MAX_STARTERS = 2;

const styles = stylex.create({
  list: {
    display: "flex",
    flexWrap: "wrap",
    gap: space.s1,
    minWidth: 0,
    // A small Button's label sits s2 inside its fill, which bleeds past the Composer text edge.
    paddingInline: `calc(var(--composer-editor-start) - ${space.s2})`,
  },
  // Keeps its room while a draft exists so the centered Composer does not move under typing.
  withheld: { visibility: "hidden" },
});

// A starter only begins the draft; the person completes and sends it.
function ComposerStarters() {
  const t = useT();
  const composerAccess = useComposer();
  const starters = useSlashCommandStarters();
  const blank = !composerAccess.useHasInput();
  const canSend = useCanSendToAgent();
  const runtimeAvailable = useRuntimeCommandsAvailable();
  const { data: providers } = useProviders();
  const available = canSend && runtimeAvailable && !needsProviderSetup(providers);
  const cwd = resolvedWorkspaceCwd(useActiveSessionWorkspace());
  const listing = useWorkspaceListFiles(available && cwd ? { cwd, limit: 32 } : undefined);
  const files = listing.isSuccess ? listing.data.data.filter(({ type }) => type === "file") : [];
  const material = files.some(({ name }) => /\.(csv|tsv)$/i.test(name))
    ? "compare"
    : files.some(({ name }) => /\.(md|txt)$/i.test(name))
      ? "verify"
      : undefined;
  if (!available || (!material && starters.length === 0)) return null;

  return (
    <div
      role="group"
      aria-label={t("composer.starters")}
      inert={!blank}
      {...stylex.props(styles.list, !blank && styles.withheld)}
    >
      {material && (
        <Button
          size="sm"
          variant="ghost"
          onClick={() => {
            startComposerFileReference(composerAccess, t(`composer.starters.${material}.prompt`));
            focusComposer(composerAccess);
          }}
        >
          {t(`composer.starters.${material}`)}
        </Button>
      )}
      {starters.slice(0, MAX_STARTERS).map(({ command, description }) => (
        <Button
          key={command}
          size="sm"
          variant="ghost"
          onClick={() => {
            startComposerSlashCommand(composerAccess, command);
            focusComposer(composerAccess);
          }}
        >
          {labelText(description, t)}
        </Button>
      ))}
    </div>
  );
}

export const composerStarters = definePlugin({
  name: "flame.builtin.composer-starters",
  setup(ctx) {
    contributeLayout(ctx.contributions, "chat.empty", {
      id: "starters",
      order: 10,
      component: ComposerStarters,
    });
  },
});
