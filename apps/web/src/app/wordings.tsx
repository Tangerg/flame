import { useCallback, type ReactNode } from "react";
import { HostWordings } from "@flame/component-sdk";
import { CalloutLabelsProvider, type CalloutLabels } from "@flame/ui";
import { isMessageKey, useT } from "@/lib/i18n/index";

/** What the application words for the shared parts and for every installed component. */
export function ApplicationWordings({ children }: { children: ReactNode }) {
  const t = useT();
  const labels: CalloutLabels = {
    note: t("callout.note"),
    tip: t("callout.tip"),
    important: t("callout.important"),
    warning: t("callout.warning"),
    caution: t("callout.caution"),
  };
  const words = useCallback(
    (key: string) => (key.startsWith("rpcError.") && isMessageKey(key) ? t(key) : undefined),
    [t],
  );
  return (
    <HostWordings value={words}>
      <CalloutLabelsProvider labels={labels}>{children}</CalloutLabelsProvider>
    </HostWordings>
  );
}
