import {
  type ComposerStatusInput,
  type SessionComponentProps,
  type ToolResultComponentProps,
  useTranslator,
} from "@flame/component-sdk";
import { recordedResultText } from "@flame/component-sdk/recorded-result";
import { Metadata, RecordBody, Steps, StepSummary } from "@flame/ui";
import { de } from "./locales/de";
import { en } from "./locales/en";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";

const catalogs = { de, en, es, fr, ja, ko, zh, "zh-TW": zhTW };

type Plan = ComposerStatusInput["steps"];

export function PlanProgress({
  input,
  locale,
}: SessionComponentProps<ComposerStatusInput>) {
  const t = useTranslator(catalogs, locale);
  return (
    input && (
      <StepSummary
        items={input.steps}
        labels={{
          title: t("title"),
          status: t,
          progress: (current, total) => t("progress", { current, total }),
          complete: (done, total) => t("complete", { done, total }),
        }}
      />
    )
  );
}

/** Show a committed plan or the literal refusal for this proposal. */
export function PlanUpdate({ context, locale }: ToolResultComponentProps) {
  const t = useTranslator(catalogs, locale);
  const { args, editedArgs, result, status } = context.toolResult;
  if (status !== "ok") {
    return <RecordBody>{recordedResultText(result)}</RecordBody>;
  }
  const steps = (editedArgs ?? args).steps as Plan;
  return steps.length ? (
    <Steps items={steps} statusLabel={t} />
  ) : (
    <Metadata>{t("cleared")}</Metadata>
  );
}
