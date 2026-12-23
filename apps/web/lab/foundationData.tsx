import { useState } from "react";
import { Facts, StatSwitch, Table, type SortDirection } from "@flame/ui";
import { foundationMessages } from "./foundationMessages";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps } from "./story";

const MODELS = [
  { name: "claude-opus-5-6", cost: 41.27, input: 18_402_113, output: 902_440, attempts: 1_204 },
  { name: "gpt-5.6-sol", cost: 18.9, input: 9_630_004, output: 312_000, attempts: 877 },
  { name: "claude-haiku-5-5", cost: 2.04, input: 6_100_250, output: 210_800, attempts: 2_310 },
  { name: "text-embedding-4-large", cost: 0.31, input: 2_400_000, output: 0, attempts: 96 },
  { name: "local/qwen4-coder", cost: 0, input: 812_000, output: 64_100, attempts: 58 },
] as const;

const MEASURES = ["cost", "input", "output", "attempts"] as const;
type Measure = (typeof MEASURES)[number];
const highest = Math.max(...MODELS.map(({ cost }) => cost));

export function TableExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [sort, setSort] = useState<{ by: Measure; direction: SortDirection }>({
    by: "cost",
    direction: "descending",
  });
  const [selected, setSelected] = useState<string | null>("gpt-5.6-sol");
  const number = new Intl.NumberFormat(locale);
  const money = new Intl.NumberFormat(locale, { style: "currency", currency: "USD" });
  const text = (model: (typeof MODELS)[number], measure: Measure) =>
    measure === "cost" ? money.format(model.cost) : number.format(model[measure]);
  const ranked = variant === views.ranked.id;
  const rows = MODELS.toSorted(
    (a, b) => (a[sort.by] - b[sort.by]) * (sort.direction === "ascending" ? 1 : -1),
  );
  return (
    <Table label={copy.usageByModel} style={ranked ? undefined : { maxHeight: "12rem" }}>
      <Table.Header>
        <Table.Column isRowHeader>{copy.model}</Table.Column>
        {MEASURES.map((measure) => (
          <Table.Column
            key={measure}
            numeric
            sort={sort.by === measure ? sort.direction : undefined}
            onSort={() => {
              const direction =
                sort.by === measure && sort.direction === "descending" ? "ascending" : "descending";
              setSort({ by: measure, direction });
              observe("sort", `${measure} ${direction}`);
            }}
          >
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
        <StatSwitch.Item key={key} value={key} label={copy[key]} disabled={key === "attempts"}>
          {key === "attempts" ? "—" : figure(key)}
        </StatSwitch.Item>
      ))}
    </StatSwitch>
  );
}
