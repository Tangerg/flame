import { useMemo, useRef, useState } from "react";
import type { ComposerReference, Translate } from "@flame/component-sdk";
import {
  Button,
  Callout,
  CellJump,
  isImeKey,
  Metadata,
  PanelSection,
  Toolbar,
  Input,
  ViewSwitcher,
} from "@flame/ui";
import { type CellValue } from "../contracts/content";
import {
  workbookLayoutSchema,
  type SheetView,
  type WorkbookLayout,
} from "../contracts/layouts";
import { METHODS } from "../contracts/methods";
import type { DocumentRead } from "./types";
import type { Draft, DraftUpdate } from "./live-draft";
import {
  CopyLink,
  selectionPreamble,
  useFocus,
  useHandoff,
  useLiveEditor,
  type LiveEditor,
  type LiveState,
} from "./live";
import type { Focus } from "./targets";
import {
  cellId,
  cellOf,
  splitCellId,
  entryText,
  mergeSuggestion,
  parseEntry,
  reconcile,
  record,
  type CellOperation,
} from "./sheets-draft";
import {
  Grid,
  bounds,
  lockOf,
  pointOf,
  rangeText,
  readRange,
  refOf,
  resolveCell,
  shownText,
  within,
  type CellRange,
  type Entry,
  type Point,
} from "./sheets-grid";
import { RevisionChanges, SheetChanges } from "./changes";
import { WorkbookResults } from "./workbook-results";
import { Comments } from "./comments";
import { DraftReview } from "./draft-review";
import { Suggestions } from "./suggestions";
import * as token from "@flame/ui/tokens.stylex";

const REFERENCE_CELLS = 200;

function selectionReference(
  document: DocumentRead,
  sheet: SheetView,
  range: CellRange,
): ComposerReference {
  const area = rangeText(range);
  const cells = sheet.cells.filter((cell) => within(range, pointOf(cell.ref)));
  const listed = cells.slice(0, REFERENCE_CELLS).map((cell) => {
    const shown = shownText(cell.shown);
    const formula =
      cell.input?.type === "formula" ? cell.input.value : undefined;
    return `${cell.ref}\t${formula && shown ? `${formula} → ${shown}` : (formula ?? shown)}`;
  });
  return {
    label: [document.document.title, sheet.name, area]
      .join(" · ")
      .replace(/\s+/gu, " ")
      .trim(),
    text: [
      ...selectionPreamble(document),
      `Sheet: ${JSON.stringify(sheet.name)} (${sheet.id})`,
      `Range: ${area}`,
      ...(listed.length
        ? ["Cells with values:", ...listed]
        : ["The range is empty."]),
      ...(cells.length > REFERENCE_CELLS
        ? [`${cells.length - REFERENCE_CELLS} more cells are not listed.`]
        : []),
      "Read this exact revision with deliverables_read_sheets. Each cell has its own expect value.",
    ].join("\n"),
  };
}

export function recalculate(
  state: Pick<LiveState, "run" | "selectRevision">,
  document: DocumentRead,
) {
  const captured = { id: document.document.id, revision: document.revision.id };
  void state.run(
    METHODS.recalculate,
    { id: captured.id, expectedRevision: captured.revision },
    (value) => state.selectRevision(value, captured),
  );
}

function describeCellOperation(
  layout: WorkbookLayout,
  operation: CellOperation,
  t: Translate,
) {
  const address = splitCellId(operation.id);
  const sheet = layout.sheets.find((entry) => entry.id === address.sheet);
  return t("sheets.op.setCell", {
    sheet: sheet?.name ?? "",
    ref: address.ref,
  });
}

function cellComment(sheet: SheetView, ref: string, t: Translate) {
  const cell = sheet.cells.find((entry) => entry.ref === ref);
  return {
    object: cellId(sheet.id, ref),
    quote: cell ? shownText(cell.shown) : "",
    label: t("sheets.op.setCell", { sheet: sheet.name, ref }),
  };
}

function describeCell(
  layout: WorkbookLayout,
  object: string,
  t: Translate,
): string | undefined {
  const cell = resolveCell(layout, object);
  return (
    cell && t("sheets.op.setCell", { sheet: cell.sheet.name, ref: cell.ref })
  );
}

// A reference always names the saved revision, never unsaved draft values.
function SheetActions({
  state,
  live,
  sheet,
  range,
  handoff,
  t,
}: {
  state: LiveState;
  live: LiveEditor<WorkbookLayout, CellOperation>;
  sheet: SheetView;
  range: CellRange;
  handoff: ReturnType<typeof useHandoff>;
  t: Translate;
}) {
  const { document, dirty } = live;
  const current = live.viewed === live.head && !live.switching;
  const object = cellId(sheet.id, rangeText(range));
  const uncalculated = sheet.cells.some(
    (cell) => cell.input?.type === "formula" && cell.shown.type === "blank",
  );
  return (
    <>
      <Toolbar label={t("sheets.actions")}>
        {handoff.menu(
          () => ({
            reference: selectionReference(document, sheet, range),
            target: {
              document: document.document.id,
              revision: document.revision.id,
              object,
            },
          }),
          dirty,
        )}
        <CopyLink state={state} live={live} object={object} t={t} />
        {uncalculated && (
          <Button
            disabled={dirty || state.blocked || !current}
            onClick={() => recalculate(state, document)}
            variant="ghost"
          >
            {t("preview.recalculate")}
          </Button>
        )}
      </Toolbar>
      {uncalculated && <Metadata>{t("sheets.pending")}</Metadata>}
      {dirty && <Metadata>{t("handoff.unsaved")}</Metadata>}
      {handoff.status}
    </>
  );
}

export function WorkbookStudio({
  state,
  document,
  sheetId,
  setSheetId,
  draft,
  onDraft,
  link,
  dateTime,
  t,
}: {
  state: LiveState;
  document: DocumentRead;
  sheetId?: string;
  setSheetId(id: string): void;
  draft: Draft<CellOperation> | undefined;
  onDraft(update: DraftUpdate<CellOperation>): void;
  link?: Focus;
  dateTime: Intl.DateTimeFormat;
  t: Translate;
}) {
  const [editing, setEditing] = useState<Entry>();
  const live = useLiveEditor(state, {
    document,
    draft,
    onDraft,
    method: METHODS.sheets,
    schema: workbookLayoutSchema,
    holding: editing !== undefined,
  });
  const { editedDraft, editable, dirty, apply, undo } = live;
  const handoff = useHandoff(state, t);
  const layout = live.read?.value;
  const [missingCell, setMissingCell] = useState(false);
  const [anchor, setAnchor] = useState<Point>({ row: 1, column: 1 });
  const [focus, setFocus] = useState<Point>({ row: 1, column: 1 });
  const entry = useRef<Entry | undefined>(undefined);
  const grid = useRef<HTMLDivElement>(null);
  const sheet =
    layout?.sheets.find((entry) => entry.id === sheetId) ?? layout?.sheets[0];
  const edits = useMemo(() => {
    const prefix = sheet ? `${sheet.id}!` : undefined;
    return new Map(
      (editedDraft?.operations ?? [])
        .filter((operation) => prefix && operation.id.startsWith(prefix))
        .map((operation) => [
          operation.id.slice(prefix!.length),
          operation.value,
        ]),
    );
  }, [editedDraft, sheet]);
  const savedCell = (ref: string) =>
    sheet?.cells.find((cell) => cell.ref === ref);
  const set = (refs: string[], value: CellValue) => {
    if (!sheet) return;
    const changes = refs
      .filter((ref) => !lockOf(sheet, pointOf(ref)))
      .map((ref) => {
        const original = savedCell(ref);
        return {
          operation: {
            type: "setCell" as const,
            id: cellId(sheet.id, ref),
            expect: original?.expect ?? "",
            value,
          },
          original,
        };
      });
    if (changes.length) apply((current) => record(current, changes));
  };
  const select = (next: Point, origin = next) => {
    setMissingCell(false);
    setFocus(next);
    setAnchor(origin);
    handoff.clear();
  };
  const edit = (next: Entry | undefined) => {
    entry.current = next;
    setEditing(next);
  };
  // Enter, Tab and blur can all end one entry; the first ends it.
  const commit = (next?: Point) => {
    const active = entry.current;
    if (!active) return;
    edit(undefined);
    set([active.ref], parseEntry(active.text));
    if (next) select(next);
  };
  const visit = (target: SheetView, area: CellRange) => {
    setSheetId(target.id);
    edit(undefined);
    select(area.start, area.end);
    grid.current?.focus({ preventScroll: true });
    grid.current?.scrollIntoView({ block: "nearest" });
  };
  const locate = (object: string) => {
    const { sheet: id, ref } = splitCellId(object);
    const target = layout?.sheets.find((entry) => entry.id === id);
    const area = readRange(ref);
    if (!target || !area) {
      setMissingCell(true);
      return;
    }
    visit(target, area);
  };
  useFocus(link, layout && live.viewed, locate);
  const range = bounds(anchor, focus);
  const address = rangeText(range);
  const jump = (input: string) => {
    const separator = input.lastIndexOf("!");
    const area = readRange(input.slice(separator + 1));
    if (!area) return t("sheets.invalidAddress");
    let target = sheet;
    if (separator !== -1) {
      const name = input.slice(0, separator).trim();
      const unquoted =
        name.startsWith("'") && name.endsWith("'")
          ? name.slice(1, -1).replaceAll("''", "'")
          : name;
      target = layout?.sheets.find(
        (entry) => entry.name.toLowerCase() === unquoted.toLowerCase(),
      );
    }
    if (!target) return t("sheets.unknownSheet");
    visit(target, area);
  };
  const focusRef = refOf(focus);
  const barText =
    editing?.ref === focusRef
      ? editing.text
      : entryText(edits.get(focusRef) ?? savedCell(focusRef)?.input);
  const focusLock = sheet && lockOf(sheet, focus);

  const describe = (operation: CellOperation, base: WorkbookLayout) => ({
    title: describeCellOperation(base, operation, t),
    original: entryText(cellOf(base, operation.id)?.input),
    revised: entryText(operation.value),
  });
  return (
    <PanelSection aria-label={t("sheets.title")}>
      {missingCell && <Callout kind="warning">{t("link.unavailable")}</Callout>}
      <DraftReview
        t={t}
        live={live}
        editor={grid}
        reconcile={reconcile}
        describe={describe}
      />
      {sheet && layout && (
        <WorkbookResults
          state={state}
          layout={layout}
          document={live.document}
          target={sheet}
          start={range.start}
          disabled={!editable || dirty || !!editing}
          t={t}
        />
      )}
      <Suggestions
        state={state}
        live={live}
        merge={mergeSuggestion}
        describe={describe}
        dateTime={dateTime}
        t={t}
      />
      <RevisionChanges live={live} dateTime={dateTime} t={t}>
        {(before, after) => (
          <SheetChanges
            before={before}
            after={after}
            onOpen={(target) => locate(cellId(target.sheet, target.ref))}
            t={t}
          />
        )}
      </RevisionChanges>
      {layout && sheet && (
        <Comments
          state={state}
          editor={grid}
          document={live.document}
          selection={cellComment(sheet, focusRef, t)}
          describe={(object) => describeCell(layout, object, t)}
          dateTime={dateTime}
          t={t}
        />
      )}
      {layout && sheet && (
        <div
          style={{
            display: "flex",
            flexDirection: "column",
            gap: token.layout.controlGap,
          }}
        >
          <div
            style={{
              display: "flex",
              minWidth: 0,
              alignItems: "center",
              gap: token.layout.controlGap,
            }}
          >
            {layout.sheets.length > 1 ? (
              <ViewSwitcher
                label={t("sheets.list")}
                allLabel={t("sheets.all")}
                value={sheet.id}
                items={layout.sheets.map(({ id, name }) => ({
                  value: id,
                  label: name,
                }))}
                onValueChange={(value) => {
                  if (value === sheet.id) return;
                  setSheetId(value);
                  edit(undefined);
                  select({ row: 1, column: 1 });
                }}
              />
            ) : (
              <bdi style={{ flex: 1, minWidth: 0, overflowWrap: "anywhere" }}>
                {sheet.name}
              </bdi>
            )}
            <CellJump
              address={address}
              labels={{
                open: t("sheets.position", { address }),
                field: t("sheets.address"),
                go: t("sheets.go"),
              }}
              onJump={jump}
            />
          </div>
          <Input
            aria-label={t("sheets.formula", { ref: focusRef })}
            value={barText}
            onChange={(event) =>
              edit({ ref: focusRef, text: event.target.value, source: "bar" })
            }
            onBlur={() => commit()}
            onKeyDown={(event) => {
              if (event.defaultPrevented || isImeKey(event.nativeEvent)) return;
              if (event.key === "Enter") {
                event.preventDefault();
                commit();
              } else if (event.key === "Escape") edit(undefined);
            }}
            readOnly={(!editable && editing?.source !== "bar") || !!focusLock}
          />
          {focusLock && <Metadata>{t(`sheets.locked.${focusLock}`)}</Metadata>}
          <Grid
            grid={grid}
            sheet={sheet}
            edits={edits}
            anchor={anchor}
            focus={focus}
            editing={editing}
            editable={editable}
            onSelect={(point, extend) => select(point, extend ? anchor : point)}
            onEdit={edit}
            onCommit={commit}
            onClear={() =>
              // Blank cells stay blank, so only cells holding content change.
              set(
                [
                  ...new Set([
                    ...sheet.cells.map((cell) => cell.ref),
                    ...edits.keys(),
                  ]),
                ].filter((ref) => within(range, pointOf(ref))),
                { type: "blank" },
              )
            }
            onUndo={undo}
            t={t}
          />
          <SheetActions
            state={state}
            live={live}
            sheet={sheet}
            range={range}
            handoff={handoff}
            t={t}
          />
        </div>
      )}
    </PanelSection>
  );
}
