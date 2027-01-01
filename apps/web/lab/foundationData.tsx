import { useState } from "react";
import { createTranslator } from "@flame/component-sdk";
import {
  ValueTable,
  type ValueTableSort,
  MoreMenu,
  CellGrid,
  CellJump,
  cellAddress,
  Facts,
  InlineLiteral,
  MissingValue,
  Readout,
  ReportTable,
  Stats,
  StatSwitch,
  Table,
  useCellGrid,
  useTableSort,
} from "@flame/ui";
import { CopyFeedback } from "./foundationClipboard";
import { foundationMessages } from "./foundationMessages";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps } from "./story";

const MODELS = [
  { name: "claude-opus-5-6", cost: 41.27, input: 18_402_113, output: 902_440, calls: 1_204 },
  { name: "gpt-5.6-sol", cost: 18.9, input: 9_630_004, output: 312_000, calls: 877 },
  { name: "claude-haiku-5-5", cost: 2.04, input: 6_100_250, output: 210_800, calls: 2_310 },
  { name: "text-embedding-4-large", cost: 0.31, input: 2_400_000, output: 0, calls: 96 },
  { name: "local/qwen4-coder", cost: 0, input: 812_000, output: 64_100, calls: 58 },
] as const;

const MEASURES = ["cost", "input", "output", "calls"] as const;
type Measure = (typeof MEASURES)[number];

export function CellGridExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const grid = useCellGrid();
  const [history, setHistory] = useState<Record<string, string>[]>([]);
  const edits = history.at(-1) ?? {};
  const scrolling = variant === views.scrolling.id;
  const readOnly = variant === views.readOnly.id;
  const locked = (row: number, column: number) =>
    variant === views.lockedCells.id && column === 2 && row >= 2 && row <= 5;
  const [rows, columns] = scrolling ? [160, 32] : [8, 4];
  const { start, end } = grid.range;
  const place = [...new Set([cellAddress(start), cellAddress(end)])].join(":");
  const values = [
    [copy.stopName, copy.time, copy.passengers],
    [copy.flowDock, "08:10", "38"],
    [copy.flowBridge, "08:22", "26"],
    [copy.flowMill, "08:40", "18"],
    [copy.flowLake, "08:55", "42"],
  ];
  return (
    <CellGrid
      grid={grid}
      address={
        <CellJump
          address={place}
          labels={{ open: copy.jumpCell + " · " + place, field: copy.cell, go: copy.go }}
          onJump={(address) => {
            const [, letter, number] = /^([a-z])(\d+)$/i.exec(address) ?? [];
            const row = Number(number);
            const column = letter ? letter.toUpperCase().charCodeAt(0) - 64 : 0;
            if (!(row >= 1 && row <= rows && column >= 1 && column <= columns)) {
              return copy.cellRange;
            }
            grid.select({ row, column });
            grid.ref.current?.focus();
            return undefined;
          }}
        />
      }
      label={copy.flowRoute}
      description={readOnly ? undefined : copy.cellKeys}
      entryLabel={(address) => copy.cellContents.replace("{address}", address)}
      rows={rows}
      columns={columns}
      getCell={({ row, column }, address) => {
        const text = edits[address] ?? values[row - 1]?.[column - 1] ?? (scrolling ? address : "");
        return {
          text,
          numeric: column === 3 && row > 1,
          changed: address in edits,
          lock: locked(row, column) ? copy.cellLocked : undefined,
        };
      }}
      readOnly={readOnly}
      onCommit={(address, text) => {
        setHistory([...history, { ...edits, [address]: text }]);
        observe("commit", address);
      }}
      onClear={({ start, end }) => {
        const next = { ...edits };
        for (let row = start.row; row <= end.row; row++) {
          for (let column = start.column; column <= end.column; column++) {
            if (!locked(row, column)) next[cellAddress({ row, column })] = "";
          }
        }
        setHistory([...history, next]);
        observe("clear");
      }}
      onUndo={() => {
        setHistory(history.slice(0, -1));
        observe("undo");
      }}
    />
  );
}

export function FactsExample({ locale, variant }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const layout =
    variant === views.rows.id ? "rows" : variant === views.pairs.id ? "pairs" : "columns";
  return (
    <Facts
      layout={layout}
      values={[
        [copy.name, copy.bankFerry],
        [copy.time, "05:45"],
        [copy.folder, <InlineLiteral>observations/east-bank/2026-05</InlineLiteral>],
        [copy.passengers, 128],
        [copy.bikes, 0],
        [copy.luggage, <MissingValue label={copy.noReading} />],
      ]}
    />
  );
}

export function ReadoutExample({ locale, variant }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const t = createTranslator({}, locale);
  const labels = {
    copyLabel: t("common.copyDetails"),
    copiedLabel: t("common.copied"),
    missingLabel: copy.noReading,
  };
  if (variant === views.inline.id) {
    const [before, after] = copy.ferryTime.split("{time}");
    return <Readout {...labels} parts={[before!, { value: "08:10" }, after!]} />;
  }
  if (variant === views.withDetails.id || variant === views.gaps.id) {
    return (
      <Readout
        {...labels}
        layout="rows"
        entries={[
          { label: copy.passengers, value: "94" },
          { label: copy.bikes, value: "0" },
          { label: copy.luggage, value: variant === views.gaps.id ? undefined : "17" },
        ]}
      />
    );
  }
  return (
    <Readout
      {...labels}
      metric={{ label: copy.crossingTimes, value: "21", unit: copy.minuteUnit }}
      change={{ label: copy.sinceYesterday, value: "−3", unit: copy.minuteUnit }}
    />
  );
}

export function StatsExample({ locale, variant }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const incomplete = variant === views.gaps.id;
  const number = new Intl.NumberFormat(locale);
  return (
    <Stats
      aria-label={copy.ferryMeasures}
      values={[
        [copy.passengers, incomplete ? 128 : number.format(1_249_800)],
        [copy.bikes, incomplete ? 0 : number.format(18_040)],
        [copy.luggage, incomplete ? <MissingValue label={copy.noReading} /> : number.format(7620)],
      ]}
    />
  );
}

export function ValueTableExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [order, setOrder] = useState<ValueTableSort>();
  const [selected, select] = useState<string | undefined>("2");
  const [sources, inspect] = useState(false);
  const plain = variant === views.plain.id;
  const rows = [
    ["05:45", 37, 6],
    ["06:30", 0, 0],
    [variant === views.gaps.id ? undefined : "08:10", undefined, 13],
    ["10:20", 65, 8],
  ].map((cells, i) => ({ cells, id: String(i + 1) }));
  const fields = ["time", "passengers", "bikes"] as const;
  return (
    <CopyFeedback locale={locale} observe={observe}>
      <ValueTable<(typeof rows)[number]>
        label={copy.ferryTraffic}
        rows={rows}
        rowKey={(row) => row.id}
        missingLabel={copy.noReading}
        columns={fields.map((field, i) => ({
          label: copy[field],
          field,
          isRowHeader: i === 0,
          numeric: i > 0,
          value: (row) => row.cells[i],
        }))}
        sorting={
          plain
            ? undefined
            : {
                value: order,
                onChange: setOrder,
                compare(left, right, { column, descending }) {
                  const a = left.cells[column],
                    b = right.cells[column];
                  if (a === undefined || b === undefined) {
                    return Number(a === undefined) - Number(b === undefined);
                  }
                  const delta =
                    typeof a === "number" && typeof b === "number"
                      ? a - b
                      : String(a).localeCompare(String(b), locale);
                  return descending ? -delta : delta;
                },
              }
        }
        selection={
          plain
            ? undefined
            : {
                value: selected,
                onChange: (key) => {
                  select(key);
                  observe("select", key ?? null);
                },
                unnamedLabel: (number) => copy.tableSelectRow.replace("{number}", String(number)),
              }
        }
        copy={
          plain
            ? undefined
            : {
                label: copy.more,
                table: copy.tableCopy,
                row: copy.tableCopyRow,
                actions: (
                  <MoreMenu.Item
                    label={sources ? copy.tableHideSource : copy.tableSource}
                    onClick={() => inspect(!sources)}
                  />
                ),
              }
        }
        source={
          sources
            ? {
                label: copy.tableIndex,
                index: (row) => row.id,
                details: <InlineLiteral>crossings.csv</InlineLiteral>,
              }
            : undefined
        }
      />
    </CopyFeedback>
  );
}

export function ReportTableExample({ variant, locale }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const { rows, column } = useTableSort(
    [
      { time: "05:45", passengers: 37, bikes: 6, luggage: 0, minutes: 18 },
      { time: "06:30", passengers: 0, bikes: 0, luggage: 0, minutes: 16 },
      {
        time: "08:10",
        passengers: variant === views.gaps.id ? undefined : 94,
        bikes: 13,
        luggage: 17,
        minutes: 21,
      },
      { time: "10:20", passengers: 65, bikes: 8, luggage: 11, minutes: 19 },
    ],
    (row, field: "time" | "passengers" | "bikes") => row[field],
    { fallback: { column: "passengers", direction: "descending" }, locale },
  );
  return (
    <ReportTable
      label={copy.ferryTraffic}
      rows={rows}
      rowKey={(row) => row.time}
      name={{ ...column("time"), label: copy.time, render: (row) => row.time }}
      compare={{ value: (row) => row.passengers }}
      columns={[
        {
          ...column("passengers"),
          label: copy.passengers,
          numeric: true,
          render: (row) => row.passengers ?? <MissingValue label={copy.noReading} />,
        },
        { ...column("bikes"), label: copy.bikes, numeric: true, render: (row) => row.bikes },
      ]}
      details={(row) => (
        <Facts
          values={[
            [copy.luggage, row.luggage],
            [copy.travelMinutes, row.minutes],
          ]}
        />
      )}
    />
  );
}

export function TableExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const { rows, column } = useTableSort(MODELS, (model, name: "name" | Measure) => model[name], {
    fallback: { column: "cost", direction: "descending" },
    locale,
  });
  const [selected, setSelected] = useState<string | null>("gpt-5.6-sol");
  const number = new Intl.NumberFormat(locale);
  const money = new Intl.NumberFormat(locale, { style: "currency", currency: "USD" });
  const text = (model: (typeof MODELS)[number], measure: Measure) =>
    measure === "cost" ? money.format(model.cost) : number.format(model[measure]);
  const scrolling = variant === views.scrolling.id;
  return (
    <Table label={copy.usageByModel} style={scrolling ? { maxHeight: "12rem" } : undefined}>
      <Table.Header>
        <Table.Column isRowHeader {...column("name")}>
          {copy.model}
        </Table.Column>
        {MEASURES.map((measure) => (
          <Table.Column key={measure} numeric {...column(measure)}>
            {copy[measure]}
          </Table.Column>
        ))}
      </Table.Header>
      <Table.Body>
        {rows.map((model) => (
          <Table.Row
            key={model.name}
            selected={selected === model.name}
            onSelectedChange={(next) => {
              setSelected(next ? model.name : null);
              observe("select", next ? model.name : "none");
            }}
          >
            <Table.RowHeader>{model.name}</Table.RowHeader>
            {MEASURES.map((measure) => (
              <Table.Cell key={measure} numeric>
                {text(model, measure)}
              </Table.Cell>
            ))}
          </Table.Row>
        ))}
      </Table.Body>
    </Table>
  );
}

export function StatSwitchExample({ locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [measure, setMeasure] = useState<Measure>("cost");
  const figure = (key: Measure) => {
    const total = MODELS.reduce((sum, model) => sum + model[key], 0);
    return new Intl.NumberFormat(
      locale,
      key === "cost"
        ? { style: "currency", currency: "USD" }
        : { notation: "compact", maximumSignificantDigits: 3 },
    ).format(total);
  };
  return (
    <StatSwitch
      aria-label={copy.usageByModel}
      value={measure}
      onValueChange={(next) => {
        setMeasure(next);
        observe("change", next);
      }}
    >
      {MEASURES.map((key) => (
        <StatSwitch.Item key={key} value={key} label={copy[key]} disabled={key === "calls"}>
          {key === "calls" ? <MissingValue label={copy.noReading} /> : figure(key)}
        </StatSwitch.Item>
      ))}
    </StatSwitch>
  );
}
