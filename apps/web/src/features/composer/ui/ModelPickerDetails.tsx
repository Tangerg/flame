import * as stylex from "@stylexjs/stylex";
import { providerDisplayName } from "@flame/ui/provider-labels";
import { color, face, space, surface, type } from "@flame/ui/tokens.stylex";
import { type SelectableModel } from "@/features/providers/public/queries";
import { reasoningEffortLabel } from "@/features/providers/public/reasoningEffort";
import { fmtTokens } from "@/lib/format";
import { activeLocale, localeToBcp47, type MessageKey, type Translate } from "@/lib/i18n/index";

const styles = stylex.create({
  content: { display: "grid", gap: space.s2, overflowWrap: "anywhere" },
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
    gap: space.s1_5,
    borderBlockStart: `1px solid ${surface.separator}`,
    margin: 0,
    padding: 0,
    paddingBlockStart: space.s2,
    listStyle: "none",
    color: color.foregroundSoft,
  },
  factRow: { display: "flex", flexWrap: "wrap", gap: `${space.s1} ${space.s3}` },
  fact: {
    flex: "1 1 0",
    minWidth: "min(100%, 7rem)",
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

export function modelPickerDetails(model: SelectableModel, t: Translate) {
  const locale = localeToBcp47(activeLocale());
  const list = new Intl.ListFormat(locale);
  const limits = model.tokenLimits;
  const cutoff = model.knowledgeCutoff;
  const facts: string[][] = [];
  function addRow(...items: (string | false)[]) {
    const values = items.filter((item) => typeof item === "string");
    if (values.length) facts.push(values);
  }

  if (limits?.contextWindow !== undefined) {
    addRow(t("composer.model.contextWindow", { tokens: fmtTokens(limits.contextWindow) }));
  }
  addRow(
    limits?.maxInputTokens !== undefined &&
      limits.maxInputTokens !== limits.contextWindow &&
      t("composer.model.maxInput", { tokens: fmtTokens(limits.maxInputTokens) }),
    limits?.maxOutputTokens !== undefined &&
      t("composer.model.maxOutput", { tokens: fmtTokens(limits.maxOutputTokens) }),
  );
  if (model.inputModalities.length) {
    addRow(
      t("composer.model.inputModalities", {
        modalities: formatModalities(model.inputModalities, list, t),
      }),
    );
  }
  if (model.outputModalities.length) {
    addRow(
      t("composer.model.outputModalities", {
        modalities: formatModalities(model.outputModalities, list, t),
      }),
    );
  }
  if (model.reasoning) {
    const levels = model.reasoningLevels.map((level) => reasoningEffortLabel(level, t));
    addRow(
      levels.length
        ? t("composer.model.reasoningLevels", { levels: list.format(levels) })
        : t("composer.model.reasoning"),
    );
  }
  addRow(
    model.toolUse && t("composer.model.toolUse"),
    model.structuredOutput && t("composer.model.structuredOutput"),
  );
  if (cutoff) {
    addRow(
      t("composer.model.knowledgeCutoff", {
        cutoff: new Date(cutoff).toLocaleDateString(locale, {
          dateStyle: "medium",
          timeZone: "UTC",
        }),
      }),
    );
  }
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
            {facts.map((row) => (
              <li key={row[0]} {...stylex.props(styles.factRow)}>
                {row.map((fact) => (
                  <span key={fact} {...stylex.props(styles.fact)}>
                    {fact}
                  </span>
                ))}
              </li>
            ))}
          </ul>
        )}
      </div>
    ),
  };
}
