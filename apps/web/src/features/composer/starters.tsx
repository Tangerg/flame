import * as stylex from "@stylexjs/stylex";
import { Button } from "@flame/ui";
import { color, corner, motion, space, type } from "@flame/ui/tokens.stylex";
import { Icon } from "@/ui/icons/index";
import { labelText, useT } from "@/lib/i18n/index";
import { contributeLayout } from "@/extensions/contributeHelpers";
import { definePlugin } from "@/extensions/definePlugin";
import { useComposer } from "@/features/composer/public/composer";
import { startComposerSlashCommand } from "@/features/composer/public/draft";
import { useSlashCommandStarters } from "@/features/composer/public/extensionPoints";
import { focusComposer } from "@/features/composer/public/focus";
import { useCanSendToAgent } from "@/features/agent/public/input";
import { resolvedWorkspaceCwd, useActiveSessionWorkspace } from "@/features/agent/public/session";
import { useRuntimeCommandsAvailable } from "@/features/connection/public/serviceStatus";
import { needsProviderSetup, useProviders } from "@/features/providers/public/queries";
import { useWorkspaceListFiles } from "@/features/workspace/public/queries";

const MAX_COMMANDS = 2;

const styles = stylex.create({
  list: {
    display: "flex",
    flexWrap: "wrap",
    justifyContent: "center",
    gap: space.s2,
    minWidth: 0,
  },
  suggestion: {
    "--button-rest-bg": "var(--app-composer-surface)",
    color: color.foregroundSoft,
    paddingInline: space.s4,
    "--starter-active": {
      default: "0",
      ":focus-visible": "1",
      "@media (hover: hover)": { ":hover": "1" },
    },
  },
  label: {
    minWidth: 0,
    position: "relative",
    insetInlineEnd: `calc(var(--starter-active) * ${space.s1_5})`,
    transitionProperty: "inset-inline-end",
    transitionDuration: motion.fast,
    transitionTimingFunction: motion.easeState,
  },
  arrow: {
    display: "flex",
    position: "absolute",
    insetInlineEnd: space.s1_5,
    color: color.muted,
    opacity: "var(--starter-active)",
    transform: { default: null, ":dir(rtl)": "scaleX(-1)" },
    transitionProperty: "opacity",
    transitionDuration: motion.fast,
  },
  // Keeps its room while a draft exists so the centered Composer does not move under typing.
  withheld: { visibility: "hidden" },
});

function Starter({ label, onClick }: { label: string; onClick: () => void }) {
  return (
    <Button
      size="sm"
      variant="ghost"
      onClick={onClick}
      {...stylex.props(styles.suggestion, corner.pill, type.uiSm)}
    >
      <span {...stylex.props(styles.label)}>{label}</span>
      <span aria-hidden {...stylex.props(styles.arrow)}>
        <Icon name="chevron-right" size="xs" />
      </span>
    </Button>
  );
}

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
        <Starter
          label={t(`composer.starters.${material}`)}
          onClick={() => {
            composerAccess.startFileReference(t(`composer.starters.${material}.prompt`));
            focusComposer(composerAccess);
          }}
        />
      )}
      {starters.slice(0, MAX_COMMANDS).map(({ command, description }) => (
        <Starter
          key={command}
          label={labelText(description, t)}
          onClick={() => {
            startComposerSlashCommand(composerAccess, command);
            focusComposer(composerAccess);
          }}
        />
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
