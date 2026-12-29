import {
  type WorkspaceComponentProps,
  useTranslator,
} from "@flame/component-sdk";
import { type CSSProperties } from "react";
import { layout } from "@flame/ui/tokens.stylex";
import { WorkspaceTree } from "./tree";
import { en } from "./locales/en";
import { de } from "./locales/de";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";

const catalogs = { en, de, es, fr, ja, ko, zh, "zh-TW": zhTW };
const view: CSSProperties = {
  display: "flex",
  flexDirection: "column",
  flex: "1 1 0",
  minHeight: 0,
};

export function FileBrowser({
  context,
  locale,
}: WorkspaceComponentProps<"files" | "changes">) {
  const t = useTranslator(catalogs, locale);
  if (!context.workspaceFiles) {
    return (
      <p role="status" style={{ marginInline: layout.compactGutter }}>
        {t("unavailable")}
      </p>
    );
  }
  return (
    <div style={view}>
      <WorkspaceTree files={context.workspaceFiles} locale={locale} t={t} />
    </div>
  );
}
