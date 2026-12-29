import { useMemo } from "react";
import {
  type ToolResultComponentProps,
  useTranslator,
} from "@flame/component-sdk";
import {
  RecordedOutput,
  RecordedRows,
} from "@flame/component-sdk/recorded-result";
import { resultContent } from "./result-content";
import { en } from "./locales/en";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { de } from "./locales/de";

const CATALOGS = { en, zh, "zh-TW": zhTW, ja, ko, es, fr, de };

/** Show the stored receipt without contacting its producer. */
export function RecordedResult({ context, locale }: ToolResultComponentProps) {
  const t = useTranslator(CATALOGS, locale);
  const tool = context.toolResult;
  const content = useMemo(() => {
    if (!tool || tool.status === "running" || tool.result === undefined) {
      throw new Error("A settled captured Tool result is required");
    }
    return resultContent(context.component.componentId, tool, t);
  }, [context.component.componentId, tool, t]);
  if (content.kind === "output") {
    return (
      <RecordedOutput
        text={content.text}
        command={tool?.command}
        page={tool?.outputPage}
        locale={locale}
      />
    );
  }
  return (
    <RecordedRows
      label={content.label}
      source={content.source}
      recorded={content.rows}
      continues={content.continues}
      notice={content.notice}
      emptyMessage={content.emptyMessage}
      locale={locale}
    />
  );
}
