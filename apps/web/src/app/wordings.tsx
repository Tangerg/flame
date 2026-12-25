import { useCallback, useMemo, type ReactNode } from "react";
import { HostWordings } from "@flame/component-sdk";
import { MarkdownLabelsProvider } from "@flame/ui";
import { isMessageKey, useT } from "@/lib/i18n/index";
import { useCodeActionLabels } from "@/ui/index";

/** What the application words for the shared parts and for every installed component. */
export function ApplicationWordings({ children }: { children: ReactNode }) {
  const t = useT();
  const code = useCodeActionLabels();
  const markdown = useMemo(
    () => ({
      callout: {
        note: t("callout.note"),
        tip: t("callout.tip"),
        important: t("callout.important"),
        warning: t("callout.warning"),
        caution: t("callout.caution"),
      },
      code,
      codeBlock: t("message.code.content"),
      table: t("message.table.content"),
      image: t("message.image.unavailable"),
      footnotes: t("message.markdown.footnotes"),
      backReference: (reference: string) => t("message.markdown.backReference", { reference }),
    }),
    [t, code],
  );
  const words = useCallback(
    (key: string) => (key.startsWith("rpcError.") && isMessageKey(key) ? t(key) : undefined),
    [t],
  );
  return (
    <HostWordings value={words}>
      <MarkdownLabelsProvider labels={markdown}>{children}</MarkdownLabelsProvider>
    </HostWordings>
  );
}
