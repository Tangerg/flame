import { useEffect, useMemo, useState } from "react";
import { failureText, type Translate } from "@flame/component-sdk";
import {
  Button,
  cellAddress,
  type CellPoint,
  Disclosure,
  Facts,
  FormField,
  Input,
  Metadata,
  Notice,
  RecordGroup,
  Select,
  Spinner,
  Toolbar,
  ToggleButton,
} from "@flame/ui";
import { contentLimits } from "../contracts/content";
import {
  transferable,
  workbookLayoutSchema,
  type SheetView,
  type WorkbookLayout,
} from "../contracts/layouts";
import type { Processing, WorkbookTransfer } from "../contracts/evidence";
import { METHODS } from "../contracts/methods";
import { LIMITS } from "../contracts/limits";
import type { DocumentRead, Header, Revision } from "./types";
import { SavedButton, type LiveState } from "./live";
import { cellId, entryText } from "./sheets-draft";
import {
  inGrid,
  readRange,
  resolveCell,
  lockOf,
  shownText,
} from "./sheets-grid";

function transferOf({
  processingJSON,
}: DocumentRead): WorkbookTransfer | undefined {
  if (!processingJSON) return undefined;
  const processing = JSON.parse(processingJSON) as Processing;
  return "sourceWorkbook" in processing ? processing : undefined;
}

function Choice({
  label,
  value,
  options,
  change,
}: {
  label: string;
  value: string;
  options: { value: string; label: string }[];
  change: (value: string) => void;
}) {
  return (
    <Select
      aria-label={label}
      placeholder={label}
      value={value || null}
      onValueChange={(id) => {
        if (id) change(id);
      }}
      options={options}
    />
  );
}

function rangeMapping(
  source: SheetView,
  range: string,
  target: SheetView,
  start: CellPoint,
) {
  const area = readRange(range);
  if (!area) return;
  const count =
    (1 + area.end.column - area.start.column) *
    (1 + area.end.row - area.start.row);
  if (count > contentLimits.editOperations) return;
  const cells = [];
  for (let row = area.start.row; row <= area.end.row; row++) {
    for (let column = area.start.column; column <= area.end.column; column++) {
      const dest = {
        column: start.column + column - area.start.column,
        row: start.row + row - area.start.row,
      };
      if (!inGrid(dest)) return;
      cells.push({
        from: cellId(source.id, cellAddress({ row, column })),
        to: cellId(target.id, cellAddress(dest)),
      });
    }
  }
  return cells;
}

function workbookCells(layout: WorkbookLayout) {
  const cells = new Map(
    layout.sheets.flatMap((sheet) =>
      sheet.cells.map((cell) => [cellId(sheet.id, cell.ref), cell] as const),
    ),
  );
  return (id: string) => {
    const address = resolveCell(layout, id);
    return address && { ...address, cell: cells.get(id) };
  };
}

function preview(
  source: ReturnType<typeof workbookCells>,
  operation: Revision["operation"],
  target: ReturnType<typeof workbookCells>,
  shown: string,
  mapping: WorkbookTransfer["cells"],
) {
  const changes = [];
  for (const { from, to } of mapping) {
    const input = source(from);
    const output = target(to);
    if (
      !input?.cell ||
      !output ||
      !transferable(input.cell, operation) ||
      lockOf(output.sheet, output.point)
    ) {
      return;
    }
    const original = output.cell;
    changes.push({
      request: { from, to, expect: original?.expect ?? "" },
      place:
        output.sheet.id === shown
          ? output.ref
          : `${output.sheet.name} · ${output.ref}`,
      before:
        original && (entryText(original.input) || shownText(original.shown)),
      after: shownText(input.cell.shown),
    });
  }
  return changes;
}

export function WorkbookResults({
  state,
  document,
  layout,
  target,
  start,
  isUnsaved,
  disabled,
  dateTime,
  t,
}: {
  state: LiveState;
  document: DocumentRead;
  layout: WorkbookLayout;
  target: SheetView;
  start: CellPoint;
  isUnsaved: boolean;
  disabled: boolean;
  dateTime: Intl.DateTimeFormat;
  t: Translate;
}) {
  const previous = useMemo(() => transferOf(document), [document]);
  const [open, setOpen] = useState(false);
  const [entries, setEntries] = useState<Header[]>();
  const [selected, setSelected] = useState(previous?.sourceWorkbook.id ?? "");
  const [sheetId, setSheetId] = useState("");
  const [range, setRange] = useState("A1");
  const [repeatRevision, setRepeatRevision] = useState<string>();
  const [reads, setReads] = useState(0);
  const reload = () => setReads((count) => count + 1);
  const [error, setError] = useState<unknown>();
  const [source, setSource] = useState<{
    revision: Revision;
    layout: WorkbookLayout;
  }>();
  const { operations, signal } = state;
  const { project, id } = document.document;
  useEffect(() => {
    if (!open) return;
    const controller = new AbortController();
    const lifetime = AbortSignal.any([signal, controller.signal]);
    setError(undefined);
    setSource(undefined);
    async function read() {
      const options: Header[] = [];
      let before: string | undefined;
      do {
        const page = await operations.query(
          METHODS.list,
          {
            limit: LIMITS.pageSize,
            ...(project ? { project } : {}),
            ...(before ? { before } : {}),
          },
          lifetime,
        );
        options.push(
          ...page.entries.filter(
            (entry) =>
              entry.format === "xlsx" &&
              entry.id !== id &&
              entry.project === project,
          ),
        );
        before = page.next;
      } while (before && !lifetime.aborted);
      if (lifetime.aborted) return;
      setEntries(options);
      const header = options.find((entry) => entry.id === selected);
      if (!header) return;
      const original = { id: header.id, revision: header.head };
      const { revision } = await operations.query(
        METHODS.read,
        original,
        lifetime,
      );
      const result = await operations.query(METHODS.sheets, original, lifetime);
      if (!lifetime.aborted) {
        setSource({
          revision,
          layout: workbookLayoutSchema.parse(JSON.parse(result.layoutJSON)),
        });
      }
    }
    void state.context.track(read).catch((reason) => {
      if (!lifetime.aborted) setError(reason);
    });
    return () => controller.abort();
  }, [
    id,
    project,
    open,
    operations,
    signal,
    selected,
    reads,
    document.revision.id,
    state.context,
  ]);
  const active =
    open && source?.revision.documentId === selected ? source : undefined;
  const sheet = sheetId
    ? active?.layout.sheets.find((s) => s.id === sheetId)
    : active?.layout.sheets[0];
  const old = previous?.sourceWorkbook;
  const repeat =
    repeatRevision === document.revision.id && selected === old?.id;
  const sourceCells = useMemo(
    () => active && workbookCells(active.layout),
    [active],
  );
  const targetCells = useMemo(
    () => active && workbookCells(layout),
    [active, layout],
  );
  const changes = useMemo(() => {
    if (!active || !sourceCells || !targetCells) return;
    const mapping = repeat
      ? previous?.cells
      : sheet && rangeMapping(sheet, range, target, start);
    if (mapping) {
      return preview(
        sourceCells,
        active.revision.operation,
        targetCells,
        target.id,
        mapping,
      );
    }
  }, [
    active,
    sheet,
    range,
    target,
    start,
    repeat,
    previous,
    sourceCells,
    targetCells,
  ]);
  return (
    <Disclosure open={open} onOpenChange={setOpen} summary={t("cells.title")}>
      {old && (
        <RecordGroup>
          <Toolbar label={t("cells.source")}>
            <Button
              variant="ghost"
              onClick={() =>
                state.open({
                  id: old.id,
                  revision: old.revision,
                  object: previous.cells[0]?.from,
                })
              }
            >
              {old.title}
            </Button>
            <ToggleButton
              size="sm"
              variant="ghost"
              pressed={repeat}
              onPressedChange={(pressed) => {
                setRepeatRevision(pressed ? document.revision.id : undefined);
                if (pressed) {
                  setSelected(old.id);
                  setSource(undefined);
                  reload();
                }
              }}
            >
              {t("cells.reuse")}
            </ToggleButton>
          </Toolbar>
          {entries && (
            <Metadata>
              {entries.some(
                (item) => item.id === old.id && item.head === old.revision,
              )
                ? t("cells.current")
                : t("cells.stale")}
            </Metadata>
          )}
        </RecordGroup>
      )}
      {error !== undefined && (
        <Notice
          status="warning"
          action={{ label: t("common.retry"), onClick: reload }}
        >
          {failureText(error, t)}
        </Notice>
      )}
      {entries?.length === 0 && <Metadata>{t("cells.empty")}</Metadata>}
      <Toolbar label={t("cells.source")}>
        {!!entries?.length && (
          <Choice
            value={
              entries.some((entry) => entry.id === selected) ? selected : ""
            }
            change={(value) => {
              setRepeatRevision(undefined);
              setSheetId("");
              setSelected(value);
            }}
            label={t("cells.source")}
            options={entries.map((item) => ({
              value: item.id,
              label: item.title,
              description: dateTime.format(new Date(item.createdAt)),
            }))}
          />
        )}
        {active && !repeat && active.layout.sheets.length > 1 && (
          <Choice
            label={t("author.sheet")}
            value={sheet?.id ?? ""}
            change={setSheetId}
            options={active.layout.sheets.map((s) => ({
              value: s.id,
              label: s.name,
            }))}
          />
        )}
        {active && (
          <Button
            variant="ghost"
            disabled={state.blocked}
            onClick={() =>
              void state.run(
                METHODS.recalculate,
                { id: selected, expectedRevision: active.revision.id },
                reload,
              )
            }
          >
            {t("cells.recalculate")}
          </Button>
        )}
        {error === undefined && (entries ? !!selected && !active : open) && (
          <Spinner isDelayed size="sm" aria-label={t("common.loading")} />
        )}
      </Toolbar>
      {active && (
        <>
          {!repeat && (
            <FormField label={t("cells.range")}>
              <Input value={range} onChange={(e) => setRange(e.target.value)} />
            </FormField>
          )}
          {changes ? (
            <Facts
              layout="rows"
              values={changes.map(({ place, before, after }) => [
                place,
                `${before || t("draft.blank")} → ${after}`,
              ])}
            />
          ) : (
            <Metadata>{t("cells.invalid")}</Metadata>
          )}
          <SavedButton
            isUnsaved={isUnsaved}
            disabled={disabled || !changes?.length}
            onClick={() => {
              if (!changes) return;
              const revision = document.revision.id;
              void state.run(
                METHODS.updateCells,
                {
                  id,
                  expectedRevision: revision,
                  source: { id: selected, revision: active.revision.id },
                  cells: changes.map((change) => change.request),
                },
                (value) => state.selectRevision(value, { id, revision }),
              );
            }}
            t={t}
          >
            {t("cells.update")}
          </SavedButton>
        </>
      )}
    </Disclosure>
  );
}
