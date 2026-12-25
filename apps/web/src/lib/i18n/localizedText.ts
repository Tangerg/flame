export function localizedText(
  text: string,
  translations: Readonly<Record<string, string>> | undefined,
  locale: string,
): string {
  if (!translations) return text;
  return translations[locale] ?? translations[locale.split("-")[0]!] ?? text;
}
