import { Notice, Select, SettingField } from "@flame/ui";
import { useLocale, useT } from "@/lib/i18n/index";
import { LOCALE } from "@/features/i18n/public/extensionPoints";
import { useExtensionPoint } from "@/extensions/selectors/extensions";
import { selectLocale } from "@/features/i18n/application/localeSelection";
import { useAsyncFeedback } from "@/lib/useAsyncFeedback";
import { APPEARANCE_FIELDS, useSettingsField } from "@/features/settings/public/fieldFocus";

export function LanguageSection() {
  const t = useT();
  const locale = useLocale();
  const locales = useExtensionPoint(LOCALE);
  const { feedback, run } = useAsyncFeedback(locales);
  const field = useSettingsField<HTMLButtonElement>(APPEARANCE_FIELDS.language);
  if (locales.length === 0) return null;

  const choose = (id: string) => {
    const chosen = locales.find((spec) => spec.id === id);
    if (!chosen) return;
    void run(async () => {
      await selectLocale(chosen);
      return { ok: true };
    }, field.label);
  };

  return (
    <>
      <SettingField
        label={field.label}
        hint={feedback.state === "busy" && <span role="status">{t("common.loading")}</span>}
      >
        <Select
          ref={field.ref}
          value={locale}
          placeholder={locale}
          onValueChange={choose}
          options={locales.map(({ id, label }) => ({ value: id, label }))}
        />
      </SettingField>
      {feedback.state === "error" && (
        <Notice
          status="warning"
          action={{ label: t("common.retry"), onClick: () => choose(locale) }}
        >
          {feedback.reason}
        </Notice>
      )}
    </>
  );
}
