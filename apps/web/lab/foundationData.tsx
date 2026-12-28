import { useState } from "react";
import {
  Facts,
  InlineLiteral,
  MissingValue,
  Stats,
  StatSwitch,
  Table,
  useTableSort,
} from "@flame/ui";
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
const highest = Math.max(...MODELS.map(({ cost }) => cost));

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
  const ranked = variant === views.ranked.id;
  return (
    <Table label={copy.usageByModel} style={ranked ? undefined : { maxHeight: "12rem" }}>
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
            {...(ranked
              ? {
                  details: <Facts values={MEASURES.map((key) => [copy[key], text(model, key)])} />,
                }
              : {
                  selected: selected === model.name,
                  onSelectedChange: (next: boolean) => {
                    setSelected(next ? model.name : null);
                    observe("select", next ? model.name : "none");
                  },
                })}
          >
            <Table.RowHeader bar={ranked ? model.cost / highest : undefined}>
              {model.name}
            </Table.RowHeader>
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
