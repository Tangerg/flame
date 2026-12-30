import {
  ArrowLeft,
  ArrowRight,
  Copy,
  Ellipsis,
  Trash,
} from "@flame/icons/react";
import type { ReactNode } from "react";
import type { Translate } from "@flame/component-sdk";
import {
  Button,
  CommitField,
  Icon,
  Metadata,
  MoreMenu,
  RecordGroup,
  Select,
  Toolbar,
  useActionConfirmation,
} from "@flame/ui";
import {
  CHART_LEGEND_POSITIONS,
  type ChartData,
  type ChartLegendPosition,
  type Frame,
} from "../contracts/content";
import type { ElementView, SlideView } from "../contracts/layouts";
import { label, slideName } from "./slides-presentation";
import { SavedButton, type ReferenceSource } from "./live";
import { ChartFields } from "./slides-chart";
import { FrameFields } from "./slides-fields";

export function selectionReference(
  slide: SlideView,
  element: ElementView | undefined,
  t: Translate,
): ReferenceSource {
  return {
    object: element?.id ?? slide.id,
    label: slideName(slide, t, element),
    excerpt: element
      ? label(element, t)
      : slide.name || t("slides.slide", { number: slide.number }),
    details: [
      `Slide ${slide.number}${slide.name ? ` ${JSON.stringify(slide.name)}` : ""}: ${slide.id}`,
      ...(element
        ? [
            `Element ${JSON.stringify(element.name)} (${element.kind}): ${element.id}`,
          ]
        : []),
      "Read this exact revision with deliverables_read_slides. The current field values are its expect values.",
    ],
  };
}

const numbered = (name: string, index: number, { length }: unknown[]) =>
  length > 1 ? `${name} ${index + 1}` : name;

export function ElementInspector({
  t,
  element,
  original,
  isCurrent,
  editable,
  revertible,
  reference,
  onFrame,
  onText,
  onChart,
  onLegend,
  onDelete,
  onRevert,
}: {
  t: Translate;
  element: ElementView;
  original: ElementView | undefined;
  isCurrent: boolean;
  editable: boolean;
  revertible: boolean;
  reference: ReactNode;
  onFrame(frame: Frame): void;
  onText(id: string, expect: string, text: string): void;
  onChart(expect: ChartData, data: ChartData): void;
  onLegend(expect: ChartLegendPosition, position: ChartLegendPosition): void;
  onDelete(): void;
  onRevert(): void;
}) {
  const legend = element.chart?.legendPosition;
  const savedLegend = original?.chart?.legendPosition;
  return (
    <RecordGroup>
      {element.frameSource && element.frameSource !== "slide" && (
        <Metadata>{t(`slides.inherited.${element.frameSource}`)}</Metadata>
      )}
      {element.frame && (
        <FrameFields
          frame={element.frame}
          editable={editable}
          onCommit={onFrame}
          t={t}
        />
      )}
      {element.text.map((run, index, runs) => {
        const saved =
          original?.text.find((entry) => entry.id === run.id)?.text ?? run.text;
        return (
          <CommitField
            type="multiline"
            key={run.id}
            label={numbered(
              t(
                element.kind === "chart"
                  ? "slides.chart.titleRun"
                  : "slides.run",
              ),
              index,
              runs,
            )}
            value={run.text}
            readOnly={!editable}
            onCommit={(text) => onText(run.id, saved, text)}
          />
        );
      })}
      {element.kind === "chart" && !element.chart && (
        <Metadata>{t("slides.chart.unsupported")}</Metadata>
      )}
      {legend && savedLegend && (
        <Select
          aria-label={t("slides.chart.legend")}
          disabled={!editable}
          value={legend}
          onValueChange={(position) => onLegend(savedLegend, position)}
          options={CHART_LEGEND_POSITIONS.map((value) => ({
            value,
            label: t(`slides.chart.legend.${value}`),
          }))}
        />
      )}
      {element.chart && original?.chart && (
        <ChartFields
          chart={element.chart}
          editable={editable}
          onCommit={(data) => onChart(original.chart!.data, data)}
          t={t}
        />
      )}
      {isCurrent && (
        <Toolbar label={t("slides.elementActions")}>
          <Button disabled={!editable} onClick={onDelete} variant="ghost">
            {t("slides.delete")}
          </Button>
          {revertible && (
            <Button disabled={!editable} onClick={onRevert} variant="ghost">
              {t("slides.revert")}
            </Button>
          )}
        </Toolbar>
      )}
      {reference}
    </RecordGroup>
  );
}

interface SlideCommands {
  onMove(offset: number): void;
  onDuplicate(): void;
  onDelete(): void;
}

function SlideMenu({
  t,
  slide,
  slideCount,
  revision,
  editable,
  dirty,
  onMove,
  onDuplicate,
  onDelete,
}: SlideCommands & {
  t: Translate;
  slide: SlideView;
  slideCount: number;
  revision: string;
  editable: boolean;
  dirty: boolean;
}) {
  const label = t("slides.slideActions");
  const removable = editable && slideCount > 1;
  const removal = useActionConfirmation(
    {
      label: t("slides.deleteSlide"),
      title: t("slides.deleteSlide.confirm", { number: slide.number }),
      description: t("slides.deleteSlide.effect"),
      cancelLabel: t("common.cancel"),
      invalidated: t("slides.deleteSlide.changed"),
      onConfirm: onDelete,
    },
    `${revision} ${slide.id}`,
    !removable,
  );
  return (
    <>
      {dirty ? (
        <SavedButton
          isUnsaved
          isIconOnly
          size="sm"
          variant="ghost"
          aria-label={label}
          t={t}
        >
          <Icon glyph={Ellipsis} />
        </SavedButton>
      ) : (
        <MoreMenu label={label}>
          <MoreMenu.Item
            icon={ArrowLeft}
            label={t("slides.moveUp")}
            disabled={!editable || slide.number === 1}
            onClick={() => onMove(-1)}
          />
          <MoreMenu.Item
            icon={ArrowRight}
            label={t("slides.moveDown")}
            disabled={!editable || slide.number === slideCount}
            onClick={() => onMove(1)}
          />
          <MoreMenu.Item
            icon={Copy}
            label={t("slides.duplicate")}
            disabled={!editable}
            onClick={onDuplicate}
          />
          <MoreMenu.Item
            icon={Trash}
            label={t("slides.deleteSlide")}
            disabled={!removable}
            variant="danger"
            onAfterClose={removal.open}
          />
        </MoreMenu>
      )}
      {removal.dialog}
    </>
  );
}

export function SlideInspector({
  t,
  slide,
  saved,
  slideCount,
  revision,
  isCurrent,
  editable,
  dirty,
  reference,
  additions,
  onText,
  ...commands
}: SlideCommands & {
  t: Translate;
  slide: SlideView;
  saved: SlideView | undefined;
  slideCount: number;
  revision: string;
  isCurrent: boolean;
  editable: boolean;
  dirty: boolean;
  reference: ReactNode;
  additions: ReactNode;
  onText(id: string, expect: string, text: string): void;
}) {
  return (
    <RecordGroup>
      {slide.notes.map((run, index, runs) => {
        const savedText =
          saved?.notes.find((entry) => entry.id === run.id)?.text ?? run.text;
        return (
          <CommitField
            type="multiline"
            key={run.id}
            label={numbered(t("slides.notes"), index, runs)}
            value={run.text}
            readOnly={!editable}
            onCommit={(text) => onText(run.id, savedText, text)}
          />
        );
      })}
      {isCurrent && (
        <Toolbar label={t("slides.slideActions")}>
          {additions}
          <SlideMenu
            t={t}
            slide={slide}
            slideCount={slideCount}
            revision={revision}
            editable={editable}
            dirty={dirty}
            {...commands}
          />
        </Toolbar>
      )}
      {reference}
    </RecordGroup>
  );
}
