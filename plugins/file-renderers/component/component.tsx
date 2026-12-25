import { type FileComponentProps, useTranslator } from "@flame/component-sdk";
import {
  HeadingLevel,
  Markdown as MarkdownText,
  Panel,
  PanelHost,
} from "@flame/ui";
import { en } from "./locales/en";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { de } from "./locales/de";

const CATALOGS = { en, zh, "zh-TW": zhTW, ja, ko, es, fr, de };

const FRONT_MATTER = /^---[ \t]*\r?\n([\s\S]*?)\r?\n---[ \t]*(?=\r?\n|$)/;

/** What a file says about itself is shown as data. Its lines keep their numbers. */
const withFrontMatter = (content: string) =>
  content.replace(FRONT_MATTER, (_, data: string) => `~~~yaml\n${data}\n~~~`);

export function Markdown({ context, locale }: FileComponentProps) {
  const file = context.file;
  if (!file) throw new Error("Markdown requires a captured file context");
  const t = useTranslator(CATALOGS, locale);
  return (
    <PanelHost density="compact">
      <Panel label={t("panel.label")} style={{ marginInline: 0 }}>
        {/* No title stands above those of the file. */}
        <HeadingLevel value={2}>
          {/* The tags of MDX are components, which have no layout of their own. */}
          <MarkdownText html={!/\.mdx$/i.test(file.path)}>
            {withFrontMatter(file.content)}
          </MarkdownText>
        </HeadingLevel>
      </Panel>
    </PanelHost>
  );
}
