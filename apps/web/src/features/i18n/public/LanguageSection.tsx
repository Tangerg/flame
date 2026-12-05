import * as stylex from "@stylexjs/stylex";
import { DropdownMenu } from "@/ui/index";
import { SelectTrigger } from "@/ui/index";
import { vocab, SystemMessage } from "@flame/ui";
import { useLocale, useT } from "@/lib/i18n/index";
import { LOCALE } from "@/features/i18n/public/extensionPoints";
import { type LocaleSpec } from "@/features/i18n/public/types";
import { useExtensionPoint } from "@/extensions/selectors/extensions";
import { selectLocale } from "@/features/i18n/application/localeSelection";
import { SettingRow } from "@/ui/settings/SettingRow";
import { useAsyncFeedback } from "@/lib/useAsyncFeedback";
import { APPEARANCE_FIELDS, useSettingsField } from "@/features/settings/public/fieldFocus";
export function LanguageSection() {
  const t = useT();
  const locale = useLocale();
  const locales = useExtensionPoint(LOCALE);
  const { feedback, run } = useAsyncFeedback(locales);
  const field = useSettingsField<HTMLButtonElement>(APPEARANCE_FIELDS.language);
  const active = locales.find((l) => l.id === locale);
  if (locales.length === 0) return null;

  const choose = (chosen: LocaleSpec) => {
    void run(async () => {
      await selectLocale(chosen);
      return { ok: true };
    }, field.label);
  };

  return (
    <SettingRow label={field.label}>
      <DropdownMenu.Root>
        <DropdownMenu.Trigger
          render={
            <SelectTrigger
              ref={field.ref}
              label={active?.label ?? locale}
              purpose={field.label}
            />
          }
        />
        <DropdownMenu.Content align="start" sideOffset={4}>
          <DropdownMenu.RadioGroup
            value={locale}
            onValueChange={(id) => {
              const chosen = locales.find((l) => l.id === id);
              if (chosen) choose(chosen);
            }}
          >
            {locales.map((l) => (
              <DropdownMenu.RadioItem
                key={l.id}
                value={l.id}
                label={l.label}
                layout="pickPlain"
                onClick={() => {
                  if (l.id === locale) choose(l);
                }}
              >
                <span {...stylex.props(vocab.truncate)}>{l.label}</span>
                <DropdownMenu.RadioCheck />
              </DropdownMenu.RadioItem>
            ))}
          </DropdownMenu.RadioGroup>
        </DropdownMenu.Content>
      </DropdownMenu.Root>
      {feedback.state === "busy" && <SystemMessage hideIcon>{t("common.loading")}</SystemMessage>}
      {feedback.state === "error" && (
        <SystemMessage
          variant="warning"
          action={
            active
              ? {
                  label: t("common.retry"),
                  onClick: () => {
                    field.ref.current?.focus();
                    choose(active);
                  },
                }
              : undefined
          }
        >
          {feedback.reason}
        </SystemMessage>
      )}
    </SettingRow>
  );
}
