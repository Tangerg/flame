import { CopyButton, Disclosure, LiteralBlock } from "@flame/ui";
import { useT } from "@/lib/i18n/index";

export function FailureDetails({ diagnostics }: { diagnostics: string }) {
  const t = useT();
  const label = t("plugins.renderFailed.details");
  return (
    <Disclosure
      summary={label}
      controls={
        <CopyButton
          showLabel
          material={diagnostics}
          label={t("startup.failed.copy")}
          copiedLabel={t("common.copied")}
        />
      }
    >
      <LiteralBlock label={label} text={diagnostics} />
    </Disclosure>
  );
}
