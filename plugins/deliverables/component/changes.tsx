import { useMemo, useState, type ReactNode } from "react";
import { failureText, type Translate } from "@flame/component-sdk";
import {
  Button,
  InlineDiff,
  Notice,
  Disclosure,
  Metadata,
  RecordButton,
  RecordGroup,
  RecordSummary,
  Select,
  SkeletonText,
} from "@flame/ui";
import * as token from "@flame/ui/tokens.stylex";
import {
  DEFAULT_PARAGRAPH_STYLE,
  PARAGRAPH_STYLES,
} from "../contracts/content";
import { LIMITS } from "../contracts/limits";
import type {
  BlockView,
  DocumentLayout,
  SheetCellView,
  SlideLayout,
  WorkbookLayout,
} from "../contracts/layouts";
import { revisionLabel } from "./archive";
import {
  compareBlocks,
  compareSheets,
  compareSlides,
  type ElementChange,
  type SlideChange,
} from "./compare";
import { blockText, numberedParagraphs, styleOf } from "./docs-draft";
import type { LiveEditor } from "./live";
import { shownText } from "./sheets-grid";
import { chartText, frameText } from "./slides-presentation";

type ChangeLine = { label?: string; original: string; revised: string };
// A change locates its target only when the shown revision still has it.
type ChangeItem<Target> = {
  key: string;
  title: string;
  status?: string;
  lines: ChangeLine[];
  target?: Target;
};

const MUTED = { color: token.color.muted };
const ROW = {
  paddingInline: token.rowInset.inline,
  paddingBlock: token.layout.rowPadding,
};

function ChangeRow<Target>({
  item,
  onOpen,
  t,
}: {
  item: ChangeItem<Target>;
  onOpen(target: Target): void;
  t: Translate;
}) {
  const description = item.lines
    .map(({ label, original, revised }) =>
      [
        label,
        original && revised && original !== revised
          ? t("changes.comparison", { original, revised })
          : original || revised,
      ]
        .filter(Boolean)
        .join(" "),
    )
    .join("\n");
  const summary = (
    <RecordSummary
      title={item.title}
      status={item.status && <span style={MUTED}>{item.status}</span>}
      description={
        item.lines.length > 0 &&
        item.lines.map((line, index) => (
          <span key={index} style={{ display: "block" }}>
            {line.label && <span style={MUTED}>{line.label} </span>}
            <InlineDiff original={line.original} revised={line.revised} />
          </span>
        ))
      }
    />
  );
  const target = item.target;
  return target === undefined ? (
    <div style={ROW}>{summary}</div>
  ) : (
    <RecordButton
      aria-label={[item.title, item.status].filter(Boolean).join(" · ")}
      aria-description={description || undefined}
      onClick={() => onOpen(target)}
    >
      {summary}
    </RecordButton>
  );
}

function ChangeList<Target>({
  items,
  onOpen,
  t,
}: {
  items: ChangeItem<Target>[];
  onOpen(target: Target): void;
  t: Translate;
}) {
  const [limit, setLimit] = useState<number>(LIMITS.pageSize);
  if (!items.length) return <Metadata>{t("changes.none")}</Metadata>;
  return (
    <>
      <RecordGroup variant="list" aria-label={t("changes.title")}>
        {items.slice(0, limit).map((item) => (
          <ChangeRow key={item.key} item={item} onOpen={onOpen} t={t} />
        ))}
      </RecordGroup>
      {items.length > limit && (
        <Button
          onClick={() => setLimit(limit + LIMITS.pageSize)}
          variant="ghost"
        >
          {t("changes.more", {
            count: Math.min(LIMITS.pageSize, items.length - limit),
          })}
        </Button>
      )}
    </>
  );
}

// The editor's revision compared with an earlier one, by default its parent.
export function RevisionChanges<T, Operation>({
  live,
  dateTime,
  t,
  children,
}: {
  live: LiveEditor<T, Operation>;
  dateTime: Intl.DateTimeFormat;
  t: Translate;
  children(before: T, after: T): ReactNode;
}) {
  const { comparison } = live;
  const before = comparison.read?.value;
  const after = live.read?.value;
  const locale = dateTime.resolvedOptions().locale;
  const options = comparison.choices.map((revision) => ({
    value: revision.id,
    label: revisionLabel(revision, locale, t),
    keywords: [revision.id, revision.createdAt],
  }));
  return (
    <Disclosure
      triggerRef={comparison.trigger}
      open={comparison.open}
      onOpenChange={comparison.setOpen}
      summary={t("changes.title")}
    >
      {comparison.base === undefined ? (
        <Metadata>{t("changes.first")}</Metadata>
      ) : (
        <>
          <Select
            aria-label={t("changes.base")}
            value={comparison.base}
            onValueChange={(value) => comparison.choose(value)}
            search={{
              label: t("history.search"),
              empty: t("common.noMatches"),
            }}
            options={
              options.length
                ? options
                : [{ value: comparison.base, label: t("changes.previous") }]
            }
          />
          {comparison.read?.error !== undefined && (
            <Notice
              status="warning"
              action={{ label: t("common.retry"), onClick: live.retry }}
            >
              {failureText(comparison.read.error, t)}
            </Notice>
          )}
          {before && after
            ? children(before, after)
            : comparison.read?.error === undefined && (
                <SkeletonText label={t("common.loading")} />
              )}
        </>
      )}
    </Disclosure>
  );
}

const textLine = (original: string, revised: string): ChangeLine[] =>
  original === revised ? [] : [{ original, revised }];

export type SlideTarget = { slide: string; element?: string };

function elementItem(
  slide: string,
  title: string,
  change: ElementChange,
  t: Translate,
): ChangeItem<SlideTarget> {
  const { element } = change;
  const key = `${slide} ${element.id}`;
  const named = `${title} · ${element.name || t(`slides.kind.${element.kind}`)}`;
  if (change.type !== "changed")
    return {
      key,
      title: named,
      status: t(`changes.${change.type}`),
      lines: [],
      target:
        change.type === "added" ? { slide, element: element.id } : undefined,
    };
  const { before } = change;
  return {
    key,
    title: named,
    lines: [
      ...change.text.flatMap((run) => textLine(run.before, run.after)),
      ...(change.frame && before.frame && element.frame
        ? [
            {
              label: t("changes.frame"),
              original: frameText(before.frame),
              revised: frameText(element.frame),
            },
          ]
        : []),
      ...(change.chart && before.chart && element.chart
        ? [
            {
              label: t("changes.chart"),
              original: chartText(before.chart.data),
              revised: chartText(element.chart.data),
            },
          ]
        : []),
      ...(change.legend
        ? [
            {
              label: t("slides.chart.legend"),
              original: before.chart?.legendPosition
                ? t(`slides.chart.legend.${before.chart.legendPosition}`)
                : "",
              revised: element.chart?.legendPosition
                ? t(`slides.chart.legend.${element.chart.legendPosition}`)
                : "",
            },
          ]
        : []),
    ],
    target: { slide, element: element.id },
  };
}

function slideItems(
  change: SlideChange,
  t: Translate,
): ChangeItem<SlideTarget>[] {
  const { slide, status } = change;
  const title = [
    t("slides.slide", { number: slide.number }),
    ...(slide.name ? [slide.name] : []),
  ].join(" · ");
  const target = status.type === "removed" ? undefined : { slide: slide.id };
  return [
    ...(status.type === "kept"
      ? []
      : [
          {
            key: slide.id,
            title,
            status:
              status.type === "moved"
                ? t("changes.moved", { number: status.from })
                : t(`changes.${status.type}`),
            lines: [],
            target,
          },
        ]),
    ...(change.notes.length
      ? [
          {
            key: `${slide.id} notes`,
            title: `${title} · ${t("changes.notes")}`,
            lines: change.notes.flatMap((run) =>
              textLine(run.before, run.after),
            ),
            target,
          },
        ]
      : []),
    ...change.elements.map((element) =>
      elementItem(slide.id, title, element, t),
    ),
  ];
}

export function SlideChanges({
  before,
  after,
  onOpen,
  t,
}: {
  before: SlideLayout;
  after: SlideLayout;
  onOpen(target: SlideTarget): void;
  t: Translate;
}) {
  const items = useMemo(
    () =>
      compareSlides(before, after).flatMap((change) => slideItems(change, t)),
    [before, after, t],
  );
  return <ChangeList items={items} onOpen={onOpen} t={t} />;
}

// A formula shows with its calculated result when there is one.
function cellText(cell: SheetCellView | undefined): string {
  if (!cell) return "";
  const shown = shownText(cell.shown);
  if (cell.input?.type !== "formula") return shown;
  return shown ? `${cell.input.value} = ${shown}` : cell.input.value;
}

export type CellTarget = { sheet: string; ref: string };

export function SheetChanges({
  before,
  after,
  onOpen,
  t,
}: {
  before: WorkbookLayout;
  after: WorkbookLayout;
  onOpen(target: CellTarget): void;
  t: Translate;
}) {
  const items = useMemo(
    () =>
      compareSheets(before, after).flatMap(({ sheet, cells }) => {
        const shown = after.sheets.some((entry) => entry.id === sheet.id);
        return cells.map((cell): ChangeItem<CellTarget> => {
          const lines = textLine(cellText(cell.before), cellText(cell.after));
          return {
            key: `${sheet.id}!${cell.ref}`,
            title: t("sheets.op.setCell", { sheet: sheet.name, ref: cell.ref }),
            status: lines.length ? undefined : t("changes.type"),
            lines,
            target: shown ? { sheet: sheet.id, ref: cell.ref } : undefined,
          };
        });
      }),
    [before, after, t],
  );
  return <ChangeList items={items} onOpen={onOpen} t={t} />;
}

export function blockTitle(block: BlockView, t: Translate): string {
  if (block.kind === "table") return t("docs.table");
  if (block.kind === "other")
    return t("docs.other", { element: block.element });
  return styleName(styleOf(block.style), t);
}

const styleName = (style: string, t: Translate) =>
  (PARAGRAPH_STYLES as readonly string[]).includes(style)
    ? t(`docs.style.${style}`)
    : style;

function styleLine(
  before: BlockView,
  after: BlockView,
  t: Translate,
): ChangeLine[] {
  if (before.kind !== "paragraph" || after.kind !== "paragraph") return [];
  const was = styleOf(before.style);
  const now = styleOf(after.style);
  return was === now
    ? []
    : [
        {
          label: t("docs.style"),
          original: styleName(was, t),
          revised: styleName(now, t),
        },
      ];
}

// Block identities are positions, so a removed block has no target and a
// list key cannot be its identity.
export function BlockChanges({
  before,
  after,
  onOpen,
  t,
}: {
  before: DocumentLayout;
  after: DocumentLayout;
  onOpen(block: string): void;
  t: Translate;
}) {
  const items = useMemo(() => {
    const numbers = new Map<BlockView, number>([
      ...numberedParagraphs(before.blocks),
      ...numberedParagraphs(after.blocks),
    ]);
    return compareBlocks(before, after).map(
      (change, index): ChangeItem<string> => {
        const { block } = change;
        const key = String(index);
        const number = numbers.get(block);
        const title = [
          number && t("docs.paragraph", { number }),
          block.kind !== "paragraph" ||
          styleOf(block.style) !== DEFAULT_PARAGRAPH_STYLE
            ? blockTitle(block, t)
            : undefined,
        ]
          .filter(Boolean)
          .join(" · ");
        if (change.type !== "changed")
          return {
            key,
            title,
            status: t(`changes.${change.type}`),
            lines:
              change.type === "added"
                ? textLine("", blockText(block))
                : textLine(blockText(block), ""),
            target: change.type === "added" ? block.id : undefined,
          };
        // Unchanged text still shows, so a style change names its paragraph.
        const text = blockText(block);
        const was = blockText(change.before);
        const style = styleLine(change.before, block, t);
        return {
          key,
          title,
          status:
            was === text && !style.length ? t("changes.formatting") : undefined,
          lines: [
            ...(was || text ? [{ original: was, revised: text }] : []),
            ...style,
          ],
          target: block.id,
        };
      },
    );
  }, [before, after, t]);
  return <ChangeList items={items} onOpen={onOpen} t={t} />;
}
