import type { ReactNode } from "react";
import { HostRemedy, HostWordings } from "@flame/component-sdk/host";
import { runtimeFailure } from "@flame/runtime-client";
import { MarkdownLabelsProvider } from "@flame/ui";
import { useSettingsRemedy } from "@/features/settings/public/remedy";
import { isMessageKey, useT } from "@/lib/i18n/index";
import { useCodeActionLabels } from "@/ui/atoms/index";

/** What the application says for the shared parts and for every installed component. */
export function ApplicationWordings({ children }: { children: ReactNode }) {
  const t = useT();
  const code = useCodeActionLabels();
  const remedyFor = useSettingsRemedy();
  const markdown = {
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
  };
  const words = (key: string) =>
    key.startsWith("rpcError.") && isMessageKey(key) ? t(key) : undefined;
  return (
    <HostWordings value={words}>
      <HostRemedy value={(error) => remedyFor(runtimeFailure(error)?.code)}>
        <MarkdownLabelsProvider labels={markdown}>{children}</MarkdownLabelsProvider>
      </HostRemedy>
    </HostWordings>
  );
}
