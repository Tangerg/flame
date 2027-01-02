import { Button, CodeBlock, formatClock, PanelSection } from "@flame/ui";
import { usePluginErrorStore, type PluginError, type PluginErrorSource } from "@/extensions/errors";
import { useLocale, useT, type MessageKey } from "@/lib/i18n/index";
import { useCodeActionLabels } from "@/ui/atoms/index";

const SOURCES: Record<PluginErrorSource, MessageKey> = {
  setup: "plugins.errorSource.setup",
  render: "plugins.errorSource.render",
  events: "plugins.errorSource.events",
  command: "plugins.errorSource.command",
  other: "plugins.errorSource.other",
};

/** What went wrong in this window, newest first. */
export function PluginErrors({
  errors,
  areNamed = false,
}: {
  errors: readonly PluginError[];
  /** They come from several places. */
  areNamed?: boolean;
}) {
  const t = useT();
  const locale = useLocale();
  const labels = useCodeActionLabels();
  const clearFor = usePluginErrorStore((state) => state.clearFor);
  return (
    <PanelSection
      title={t("plugins.errors.title")}
      actions={
        <Button
          variant="tertiary"
          size="sm"
          onClick={() => {
            for (const plugin of new Set(errors.map(({ plugin }) => plugin))) {
              clearFor(plugin);
            }
          }}
        >
          {t("plugins.errors.clear")}
        </Button>
      }
    >
      {errors.toReversed().map(({ id, plugin, source, message, detail, timestamp }) => (
        <CodeBlock
          key={id}
          label={message}
          caption={[areNamed && plugin, t(SOURCES[source]), formatClock(locale, timestamp)]
            .filter(Boolean)
            .join(" · ")}
          labels={labels}
        >
          {detail && !detail.includes(message) ? `${message}\n\n${detail}` : (detail ?? message)}
        </CodeBlock>
      ))}
    </PanelSection>
  );
}
