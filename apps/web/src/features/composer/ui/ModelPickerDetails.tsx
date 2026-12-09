import * as stylex from "@stylexjs/stylex";
import { providerDisplayName } from "@flame/ui/provider-labels";
import { color, face, space, type } from "@flame/ui/tokens.stylex";
import { type SelectableModel } from "@/features/providers/public/queries";
import { reasoningEffortLabel } from "@/features/providers/public/reasoningEffort";
import { fmtTokens } from "@/lib/format";
import { activeLocale, localeToBcp47, type MessageKey, type Translate } from "@/lib/i18n/index";

const styles = stylex.create({
  content: { display: "grid", gap: space.s3, overflowWrap: "anywhere" },
  identity: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "baseline",
    columnGap: space.s3,
    rowGap: space.s0_5,
    margin: 0,
  },
  modelId: { color: color.muted, userSelect: "text" },
  facts: {
    display: "grid",
    gridTemplateColumns: "repeat(auto-fit, minmax(min(100%, 8rem), 1fr))",
    gap: `${space.s1_5} ${space.s3}`,
    margin: 0,
    padding: 0,
    listStyle: "none",
    color: color.muted,
  },
});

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

function modelInputFacts(model: SelectableModel, list: Intl.ListFormat, t: Translate) {
  const contextWindow = model.tokenLimits?.contextWindow;
  const facts: string[] = [];
  if (contextWindow !== undefined)
    facts.push(t("composer.model.contextWindow", { tokens: fmtTokens(contextWindow) }));
  if (model.inputModalities.length)
    facts.push(
      t("composer.model.inputModalities", {
        modalities: formatModalities(model.inputModalities, list, t),
      }),
    );
  return facts;
}

function modelDetails(model: SelectableModel, list: Intl.ListFormat, t: Translate) {
  const tokenLimits = model.tokenLimits;
  return [
    ...modelInputFacts(model, list, t),
    model.reasoning
      ? model.reasoningLevels.length
        ? t("composer.model.reasoningLevels", {
            levels: list.format(
              model.reasoningLevels.map((level) => reasoningEffortLabel(level, t)),
            ),
          })
        : t("composer.model.reasoning")
      : null,
    tokenLimits?.maxInputTokens !== undefined &&
    tokenLimits.maxInputTokens !== tokenLimits.contextWindow
      ? t("composer.model.maxInput", { tokens: fmtTokens(tokenLimits.maxInputTokens) })
      : null,
    tokenLimits?.maxOutputTokens !== undefined
      ? t("composer.model.maxOutput", { tokens: fmtTokens(tokenLimits.maxOutputTokens) })
      : null,
    model.outputModalities.length
      ? t("composer.model.outputModalities", {
          modalities: formatModalities(model.outputModalities, list, t),
        })
      : null,
    model.toolUse ? t("composer.model.toolUse") : null,
    model.structuredOutput ? t("composer.model.structuredOutput") : null,
    model.knowledgeCutoff
      ? t("composer.model.knowledgeCutoff", { cutoff: model.knowledgeCutoff })
      : null,
  ].filter((fact) => fact !== null);
}

export function modelPickerDetails(model: SelectableModel, t: Translate) {
  const list = new Intl.ListFormat(localeToBcp47(activeLocale()));
  const facts = modelDetails(model, list, t);
  return {
    title: model.label,
    body: (
      <div {...stylex.props(styles.content, type.uiSm)}>
        <p {...stylex.props(styles.identity)}>
          <bdi>{providerDisplayName(model.provider)}</bdi>
          {model.id !== model.label && (
            <code dir="ltr" {...stylex.props(face.mono, type.uiXs, styles.modelId)}>
              {model.id}
            </code>
          )}
        </p>
        {facts.length > 0 && (
          <ul {...stylex.props(styles.facts)}>
            {facts.map((fact) => (
              <li key={fact}>{fact}</li>
            ))}
          </ul>
        )}
      </div>
    ),
  };
}
