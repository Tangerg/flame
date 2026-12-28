import { Facts, InlineLiteral, RecordMeta } from "@flame/ui";
import { providerDisplayName } from "@flame/ui/provider-labels";
import type { SelectableModel } from "@/features/providers/public/queries";
import { reasoningEffortLabel } from "@/features/providers/public/reasoningEffort";
import { activeLocale, localeToBcp47, type MessageKey, type Translate } from "@/lib/i18n/index";

const modalityLabels = new Map<string, MessageKey>([
  ["text", "composer.model.modality.text"],
  ["image", "composer.model.modality.image"],
  ["audio", "composer.model.modality.audio"],
  ["video", "composer.model.modality.video"],
  ["pdf", "composer.model.modality.pdf"],
]);

function formatModalities(modalities: readonly string[], list: Intl.ListFormat, t: Translate) {
  return list.format(
    modalities.map((modality) => {
      const label = modalityLabels.get(modality);
      return label === undefined ? modality : t(label);
    }),
  );
}

export function modelPickerDetails(model: SelectableModel, t: Translate) {
  const locale = localeToBcp47(activeLocale());
  const list = new Intl.ListFormat(locale);
  const { tokenLimits: limits, knowledgeCutoff } = model;
  const tokens = (value?: number) =>
    value === undefined ? undefined : t("composer.model.tokenCount", { tokens: value });
  const levels = model.reasoning
    ? model.reasoningLevels.map((level) => reasoningEffortLabel(level, t))
    : [];
  const capabilities: string[] = [];
  if (model.reasoning && !levels.length) capabilities.push(t("composer.model.reasoning"));
  if (model.toolUse) capabilities.push(t("composer.model.toolUse"));
  if (model.structuredOutput) capabilities.push(t("composer.model.structuredOutput"));

  return {
    title: model.label,
    body: (
      <>
        <RecordMeta>
          <bdi>{providerDisplayName(model.provider)}</bdi>
          {model.id !== model.label && <InlineLiteral>{model.id}</InlineLiteral>}
        </RecordMeta>
        <Facts
          layout="rows"
          values={[
            [t("composer.model.contextWindow"), tokens(limits?.contextWindow)],
            [
              t("composer.model.maxInput"),
              limits?.maxInputTokens !== limits?.contextWindow && tokens(limits?.maxInputTokens),
            ],
            [t("composer.model.maxOutput"), tokens(limits?.maxOutputTokens)],
            [t("composer.model.inputModalities"), formatModalities(model.inputModalities, list, t)],
            [
              t("composer.model.outputModalities"),
              formatModalities(model.outputModalities, list, t),
            ],
            [t("composer.model.reasoningLevels"), list.format(levels)],
            [t("composer.model.capabilities"), list.format(capabilities)],
            [
              t("composer.model.knowledgeCutoff"),
              knowledgeCutoff &&
                new Date(knowledgeCutoff).toLocaleDateString(locale, {
                  dateStyle: "medium",
                  timeZone: "UTC",
                }),
            ],
          ]}
        />
      </>
    ),
  };
}
