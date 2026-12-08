import * as stylex from "@stylexjs/stylex";
import { SelectTrigger } from "@/ui/index";
import { vocab, Alert, Icon, Button, Dropdown } from "@flame/ui";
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
      <Dropdown>
        <SelectTrigger ref={field.ref} label={active?.label ?? locale} purpose={field.label} />
        <Dropdown.Popover placement="bottom start">
          <Dropdown.Menu>
            <Dropdown.Section
              selectionMode="single"
              selectedKeys={[locale]}
              onSelectionChange={([id]) => {
                const chosen = locales.find((l) => l.id === id);
                if (chosen) choose(chosen);
              }}
            >
              {locales.map((l) => (
                <Dropdown.Item
                  id={l.id}
                  textValue={l.label}
                  key={l.id}
                  onClick={() => {
                    if (l.id === locale) choose(l);
                  }}
                >
                  <span {...stylex.props(vocab.truncate)}>{l.label}</span>
                  <Dropdown.ItemIndicator />
                </Dropdown.Item>
              ))}
            </Dropdown.Section>
          </Dropdown.Menu>
        </Dropdown.Popover>
      </Dropdown>
      {feedback.state === "busy" && (
        <Alert status="default">
          <Alert.Content>
            <Alert.Description>{t("common.loading")}</Alert.Description>
          </Alert.Content>
        </Alert>
      )}
      {feedback.state === "error" && (
        <Alert status="warning">
          <Alert.Indicator />
          <Alert.Content>
            <Alert.Description>{feedback.reason}</Alert.Description>
          </Alert.Content>
          {active && (
            <Button
              size="sm"
              variant="tertiary"
              onClick={() => {
                field.ref.current?.focus();
                choose(active);
              }}
            >
              {t("common.retry")}
            </Button>
          )}
        </Alert>
      )}
    </SettingRow>
  );
}
