import { createElement, useMemo } from "react";
import { localizedText, type CapturedSession } from "@flame/component-sdk";
import type { SessionActionSpec } from "@/features/navigation/public/sessionActions";
import { PluginBoundary } from "@/extensions/host/PluginBoundary";
import { Waiting } from "@/ui/deferred";
import { ContentDialog, SkeletonForm } from "@flame/ui";
import { useLocale, useT } from "@/lib/i18n/index";

export function SessionActionDialog({
  action,
  session,
  close,
  finalFocus,
}: {
  action: SessionActionSpec;
  session: CapturedSession;
  close(): void;
  finalFocus(): HTMLElement | false;
}) {
  const t = useT();
  const title = localizedText(action.title, action.localizedTitles, useLocale());
  const input = useMemo(
    () => ({
      cancelLabel: t("common.cancel"),
      closeLabel: t("common.close"),
      close,
    }),
    [close, t],
  );
  return (
    <ContentDialog
      open
      title={title}
      closeLabel={input.closeLabel}
      size="sm"
      onClose={close}
      finalFocus={finalFocus}
    >
      <PluginBoundary plugin={action.id} label={title}>
        <Waiting value={<SkeletonForm variant="dialog" label={t("common.loading")} />}>
          {createElement(action.component, { session, input })}
        </Waiting>
      </PluginBoundary>
    </ContentDialog>
  );
}
