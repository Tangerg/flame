import { useEffect } from "react";
import { useTranslator, type PluginComponentProps } from "@flame/component-sdk";
import { en } from "./locales/en";
import { de } from "./locales/de";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";

const catalogs = { en, de, es, fr, ja, ko, zh, "zh-TW": zhTW };

// The other prompts assume a change, a failure or a plan already exists.
const STARTERS: ReadonlySet<string> = new Set(["/explain"]);

export function CodingPrompts({ context, locale }: PluginComponentProps) {
  const { registerComposerSlashHint } = context;
  const t = useTranslator(catalogs, locale);
  useEffect(() => {
    const registrations = Object.keys(en).map((command) =>
      registerComposerSlashHint({
        command,
        description: t(command),
        starter: STARTERS.has(command),
      }),
    );
    return () => {
      for (const unregister of registrations) {
        unregister();
      }
    };
  }, [registerComposerSlashHint, t]);
  return null;
}
