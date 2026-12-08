import * as stylex from "@stylexjs/stylex";
import { useRef, useState, type RefObject } from "react";
import { CircleInfo } from "@flame/icons/react";
import { Popover, Button, Tooltip, Icon } from "@flame/ui";
import { color, space, type, weight } from "@flame/ui/tokens.stylex";
import { type SelectableModel } from "@/features/providers/public/queries";
import { reasoningEffortLabel } from "@/features/providers/public/reasoningEffort";
import { fmtTokens } from "@/lib/format";
import {
  activeLocale,
  localeToBcp47,
  type MessageKey,
  type Translate,
  useT,
} from "@/lib/i18n/index";

const styles = stylex.create({
  panel: {
    width: "280px",
    maxWidth: "var(--available-width)",
    maxHeight: "min(320px, var(--available-height))",
    overflowY: "auto",
    overscrollBehavior: "contain",
    padding: space.s3,
  },
  name: {
    margin: 0,
    fontWeight: weight.medium,
    overflowWrap: "anywhere",
  },
  facts: {
    display: "grid",
    gap: space.s1_5,
    margin: 0,
    marginBlockStart: space.s2,
    padding: 0,
    listStyle: "none",
    color: color.muted,
    overflowWrap: "anywhere",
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

export function modelInputSummary(model: SelectableModel, list: Intl.ListFormat, t: Translate) {
  return modelInputFacts(model, list, t).join(" · ");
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

export function ModelPickerDetails({
  anchor,
  model,
}: {
  anchor: RefObject<HTMLDivElement | null>;
  model: SelectableModel;
}) {
  const t = useT();
  const content = useRef<HTMLDivElement>(null);
  const [openedModel, setOpenedModel] = useState<SelectableModel | null>(null);
  const current = openedModel ?? model;
  const list = new Intl.ListFormat(localeToBcp47(activeLocale()));
  const facts = modelDetails(current, list, t);
  if (facts.length === 0) return null;

  return (
    <Popover
      open={openedModel !== null}
      onOpenChange={(open) => setOpenedModel(open ? model : null)}
    >
      <Button
        aria-label={t("composer.model.details", { model: model.label })}
        variant="ghost"
        isIconOnly
        size="sm"
      >
        <Icon glyph={CircleInfo} size="xs" />
      </Button>
      <Popover.Content
        placement="right bottom"
        ref={content}
        anchor={anchor}
        aria-label={t("composer.model.details", { model: current.label })}
        initialFocus={content}
        className={stylex.props(styles.panel).className}
      >
        <Popover.Dialog>
          <p {...stylex.props(styles.name, type.uiSm)}>{current.label}</p>
          <ul {...stylex.props(styles.facts, type.uiSm)}>
            {facts.map((fact) => (
              <li key={fact}>{fact}</li>
            ))}
          </ul>
        </Popover.Dialog>
      </Popover.Content>
    </Popover>
  );
}
