import { createElement, useMemo } from "react";
import * as stylex from "@stylexjs/stylex";
import { localizedText, type CapturedSession } from "@flame/component-sdk";
import { type SessionActionSpec } from "@/features/navigation/public/sessionActions";
import { PluginBoundary } from "@/extensions/host/PluginBoundary";
import { Waiting } from "@/ui/deferred";
import { ContentDialog, Skeleton, SkeletonGroup } from "@flame/ui";
import { layout, radius, space } from "@flame/ui/tokens.stylex";
import { useLocale, useT } from "@/lib/i18n/index";

const styles = stylex.create({
  pending: { display: "grid", gap: layout.sectionGap },
  field: { height: space.s9, borderRadius: radius.field },
  actions: { display: "flex", justifyContent: "flex-end", gap: layout.contentGap },
  button: { height: "var(--control-height-md)", width: "3.75rem", borderRadius: radius.button },
});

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
  const waiting = (
    <SkeletonGroup label={t("common.loading")} {...stylex.props(styles.pending)}>
      <Skeleton {...stylex.props(styles.field)} />
      <div {...stylex.props(styles.actions)}>
        <Skeleton {...stylex.props(styles.button)} />
        <Skeleton {...stylex.props(styles.button)} />
      </div>
    </SkeletonGroup>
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
        <Waiting value={waiting}>{createElement(action.component, { session, input })}</Waiting>
      </PluginBoundary>
    </ContentDialog>
  );
}
