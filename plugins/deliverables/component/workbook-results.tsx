import { useEffect, useMemo, useState } from "react";
import { z } from "zod/v4";
import { failureText, type Translate } from "@flame/component-sdk";
import {
  Button,
  Callout,
  Disclosure,
  FormField,
  Input,
  ListBox,
  Metadata,
  RecordGroup,
  Select,
  Toolbar,
  ToggleButton,
} from "@flame/ui";
import {
  cellAddressSchema,
  cellRangeSchema,
  contentLimits,
} from "../contracts/content";
import {
  transferable,
  workbookLayoutSchema,
  type SheetView,
  type WorkbookLayout,
} from "../contracts/layouts";
import { METHODS } from "../contracts/methods";
import { LIMITS } from "../contracts/limits";
import type { DocumentRead, Header, Revision } from "./types";
import type { LiveState } from "./live";
import { cellId, entryText } from "./sheets-draft";
import {
  bounds,
  lockOf,
  pointOf,
  refOf,
  shownText,
  type Point,
} from "./sheets-grid";

const evidence = z.object({
  sourceWorkbook: z.object({
    id: z.string(),
    revision: z.string(),
    sha256: z.string(),
    title: z.string(),
  }),
  cells: z.array(z.object({ from: z.string(), to: z.string() })),
});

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
      value={value || null}
      items={options}
      onValueChange={(id) => {
        if (id) change(id);
      }}
    >
      <Select.Trigger aria-label={label}>
        {value ? <Select.Value /> : label}
        <Select.Indicator />
      </Select.Trigger>
      <Select.Popover>
        <ListBox>
          {(option) => (
            <ListBox.Item id={option.value} textValue={option.label}>
              {option.label}
              <ListBox.ItemIndicator />
            </ListBox.Item>
          )}
        </ListBox>
      </Select.Popover>
    </Select>
  );
}

function rangeMapping(
  source: SheetView,
  range: string,
  target: SheetView,
  start: Point,
) {
  if (
    !cellAddressSchema.safeParse(range).success &&
    !cellRangeSchema.safeParse(range).success
  )
    return;
  const [a, b = a] = range.split(":");
  const area = bounds(pointOf(a!), pointOf(b!));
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
      if (dest.row > 1048576 || dest.column > 16384) return;
      cells.push({
        from: cellId(source.id, refOf({ row, column })),
        to: cellId(target.id, refOf(dest)),
      });
    }
  }
  return cells;
}

function workbookCells(layout: WorkbookLayout) {
  const sheets = new Map(layout.sheets.map((sheet) => [sheet.id, sheet]));
  const cells = new Map(
    layout.sheets.flatMap((sheet) =>
      sheet.cells.map((cell) => [cellId(sheet.id, cell.ref), cell] as const),
    ),
  );
  return (id: string) => {
    const separator = id.lastIndexOf("!");
    const sheet = sheets.get(id.slice(0, separator));
    const ref = id.slice(separator + 1);
    if (sheet && separator > 0 && cellAddressSchema.safeParse(ref).success)
      return { sheet, ref, cell: cells.get(id) };
  };
}

function preview(
  source: ReturnType<typeof workbookCells>,
  operation: Revision["operation"],
  target: ReturnType<typeof workbookCells>,
  mapping: z.infer<typeof evidence>["cells"],
) {
  const changes = [];
  for (const { from, to } of mapping) {
    const input = source(from);
    const output = target(to);
    if (
      !input?.cell ||
      !output ||
      !transferable(input.cell, operation) ||
      lockOf(output.sheet, pointOf(output.ref))
    )
      return;
    const original = output.cell;
    changes.push({
      request: { from, to, expect: original?.expect ?? "" },
      description:
        input.sheet.name +
        "!" +
        input.ref +
        " → " +
        output.sheet.name +
        "!" +
        output.ref +
        "  ·  " +
        (original
          ? entryText(original.input) || shownText(original.shown)
          : "∅") +
        " → " +
        shownText(input.cell.shown),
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
  disabled,
  t,
}: {
  state: LiveState;
  document: DocumentRead;
  layout: WorkbookLayout;
  target: SheetView;
  start: Point;
  disabled: boolean;
  t: Translate;
}) {
  const previous = useMemo(
    () =>
      document.processingJSON
        ? evidence.safeParse(JSON.parse(document.processingJSON)).data
        : undefined,
    [document.processingJSON],
  );
  const [open, setOpen] = useState(false);
  const [entries, setEntries] = useState<Header[]>();
  const [selected, setSelected] = useState(previous?.sourceWorkbook.id ?? "");
  const [sheetId, setSheetId] = useState("");
  const [range, setRange] = useState("A1");
  const [repeatRevision, setRepeatRevision] = useState<string>();
  const [retry, setRetry] = useState(0);
  const [error, setError] = useState("");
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
    setError("");
    setEntries(undefined);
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
      if (!lifetime.aborted)
        setSource({
          revision,
          layout: workbookLayoutSchema.parse(JSON.parse(result.layoutJSON)),
        });
    }
    void state.context.track(read).catch((reason) => {
      if (!lifetime.aborted) setError(failureText(reason));
    });
    return () => controller.abort();
  }, [
    id,
    project,
    open,
    operations,
    signal,
    selected,
    retry,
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
    if (mapping)
      return preview(
        sourceCells,
        active.revision.operation,
        targetCells,
        mapping,
      );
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
    <Disclosure open={open} onOpenChange={setOpen}>
      <Disclosure.Heading>
        <Disclosure.Trigger>
          {t("cells.title")}
          <Disclosure.Indicator />
        </Disclosure.Trigger>
      </Disclosure.Heading>
      <Disclosure.Content>
        <Disclosure.Body>
          {old && (
            <RecordGroup>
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
                {old.title} · {old.revision.slice(0, 12)}
              </Button>
              <Metadata>{old.sha256}</Metadata>
              {entries && (
                <Metadata>
                  {entries.some(
                    (item) => item.id === old.id && item.head === old.revision,
                  )
                    ? t("cells.current")
                    : t("cells.stale")}
                </Metadata>
              )}
              <ToggleButton
                size="sm"
                variant="ghost"
                pressed={repeat}
                onPressedChange={(pressed) => {
                  setRepeatRevision(pressed ? document.revision.id : undefined);
                  if (pressed) {
                    setSelected(old.id);
                    setSource(undefined);
                    setRetry((v) => v + 1);
                  }
                }}
              >
                {t("cells.reuse")}
              </ToggleButton>
              {previous.cells.map(({ from, to }) => (
                <Metadata key={to}>
                  {from} → {to}
                </Metadata>
              ))}
            </RecordGroup>
          )}
          <Toolbar label={t("cells.title")}>
            {entries?.length ? (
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
                  label: item.title + " · " + item.head.slice(0, 12),
                }))}
              />
            ) : (
              <Metadata>
                {entries ? t("cells.empty") : !error && t("reading")}
              </Metadata>
            )}
            <Button variant="ghost" onClick={() => setRetry((v) => v + 1)}>
              {t("refresh")}
            </Button>
          </Toolbar>
          {error && <Callout kind="warning">{error}</Callout>}
          {active && (
            <>
              <Toolbar label={t("cells.source")}>
                {!repeat && (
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
                <Button
                  variant="ghost"
                  disabled={state.blocked}
                  onClick={() =>
                    void state.run(
                      METHODS.recalculate,
                      { id: selected, expectedRevision: active.revision.id },
                      () => setRetry((v) => v + 1),
                    )
                  }
                >
                  {t("cells.recalculate")}
                </Button>
              </Toolbar>
              {!repeat && (
                <FormField label={t("cells.range")}>
                  <Input
                    value={range}
                    onChange={(e) =>
                      setRange(e.target.value.toUpperCase().trim())
                    }
                  />
                </FormField>
              )}
              {changes ? (
                <RecordGroup>
                  {changes.map((change) => (
                    <Metadata key={change.request.to}>
                      {change.description}
                    </Metadata>
                  ))}
                </RecordGroup>
              ) : (
                <Metadata>{t("cells.invalid")}</Metadata>
              )}
              <Button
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
              >
                {t("cells.update")}
              </Button>
            </>
          )}
        </Disclosure.Body>
      </Disclosure.Content>
    </Disclosure>
  );
}
