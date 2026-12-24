import { useRef, useState, type CSSProperties } from "react";
import type { Translate } from "@flame/component-sdk";
import type { UsageBucket } from "@flame/runtime-client/wire";
import {
  Button,
  EmptyState,
  Facts,
  FilterBar,
  ListBox,
  PanelSection,
  SearchField,
  Select,
  Table,
  useTableSort,
} from "@flame/ui";
import { providerDisplayName } from "@flame/ui/provider-labels";
import * as token from "@flame/ui/tokens.stylex";
import {
  costText,
  measured,
  MEASURES,
  tokenLabel,
  TOKENS,
  type Formatters,
  type Measure,
} from "./figures";
import { Missing } from "./overview";
import { GROUPS, type Grouping, type Sources } from "./reports";

/** Fewer sources than this are read faster than they are searched. */
const WORTH_SEARCHING = 10;

const provider: CSSProperties = { color: token.color.muted };

function identify(
  { group, names }: Sources,
  bucket: UsageBucket,
  t: Translate,
  fmt: Formatters,
) {
  const id =
    bucket.sessionId ?? bucket.projectId ?? bucket.origin ?? bucket.day;
  const key = [bucket.provider, bucket.model, id].filter(Boolean).join("/");
  const by = bucket.provider && providerDisplayName(bucket.provider);
  if (bucket.model) return { key, title: bucket.model, by };
  if (by) return { key, title: by };
  if (!id) return { key, title: t("bucket.unattached") };
  if (group === "byDay") return { key, title: fmt.day(id) };
  if (group === "byOrigin")
    return {
      key,
      title: ["human", "model", "automatic"].includes(id)
        ? t(`bucket.byOrigin.${id}`)
        : id,
    };
  return { key, title: names.get(id) || id };
}

export function Breakdown({
  sources,
  currency,
  measure,
  group,
  onGroupChange,
  t,
  fmt,
  locale,
}: {
  sources: Sources;
  currency: string;
  measure: Measure;
  group: Grouping;
  onGroupChange: (group: Grouping) => void;
  t: Translate;
  fmt: Formatters;
  locale: string;
}) {
  const { items } = sources.report;
  const [filter, setFilter] = useState("");
  const input = useRef<HTMLInputElement>(null);
  const byDay = sources.group === "byDay";
  const query = filter.trim().toLocaleLowerCase();
  const highest = Math.max(
    ...items.map((bucket) => measured(bucket, measure, currency) ?? 0),
  );
  const matches = items
    .map((bucket) => ({ bucket, ...identify(sources, bucket, t, fmt) }))
    .filter(({ key, title, by }) =>
      [key, title, by].some((text) =>
        text?.toLocaleLowerCase().includes(query),
      ),
    );
  const { rows, column, reset } = useTableSort(
    matches,
    ({ bucket, key, title }, name: "source" | Measure) =>
      name === "source"
        ? byDay
          ? key
          : title
        : measured(bucket, name, currency),
    {
      fallback: {
        column: byDay ? "source" : measure,
        direction: "descending",
      },
      locale,
    },
  );
  const cells: Record<Measure, (bucket: UsageBucket) => string> = {
    cost: (bucket) => costText(bucket, fmt),
    input: ({ tokens }) => (tokens.input ? fmt.count(tokens.input) : ""),
    output: ({ tokens }) => (tokens.output ? fmt.count(tokens.output) : ""),
  };
  return (
    <PanelSection
      title={t("breakdown.title")}
      actions={
        <Select
          variant="secondary"
          value={group}
          onValueChange={(value) => {
            if (value === null) return;
            setFilter("");
            reset();
            onGroupChange(value as Grouping);
          }}
          items={GROUPS.map((value) => ({
            value,
            label: t(`group.${value}`),
          }))}
        >
          <Select.Trigger aria-label={t("group.label")}>
            <Select.Value />
            <Select.Indicator />
          </Select.Trigger>
          <Select.Popover>
            <ListBox>
              {(option) => (
                <ListBox.Item
                  id={option.value}
                  textValue={option.label}
                  disabled={option.disabled}
                >
                  {option.label}
                  <ListBox.ItemIndicator />
                </ListBox.Item>
              )}
            </ListBox>
          </Select.Popover>
        </Select>
      }
    >
      {!byDay && (items.length >= WORTH_SEARCHING || filter) && (
        <FilterBar
          label={t("controls.label")}
          search={
            <SearchField value={filter} onClear={() => setFilter("")}>
              <SearchField.Group>
                <SearchField.SearchIcon />
                <SearchField.Input
                  ref={input}
                  aria-label={t("filter.label")}
                  placeholder={t("filter.placeholder")}
                  onChange={(event) => setFilter(event.target.value)}
                />
                <SearchField.ClearButton
                  aria-label={t("common.clearFilters")}
                />
              </SearchField.Group>
            </SearchField>
          }
        />
      )}
      {rows.length > 0 ? (
        <Table label={t("breakdown.group")}>
          <Table.Header>
            <Table.Column isRowHeader {...column("source")}>
              {t(`group.${sources.group}`)}
            </Table.Column>
            {MEASURES.map((field) => (
              <Table.Column key={field} numeric {...column(field)}>
                {t(
                  field === "cost"
                    ? "column.cost"
                    : `fact.tokens.${field}Tokens`,
                )}
              </Table.Column>
            ))}
          </Table.Header>
          <Table.Body>
            {rows.map(({ bucket, key, title, by }) => {
              const value = measured(bucket, measure, currency);
              return (
                <Table.Row
                  key={key}
                  details={<Details bucket={bucket} t={t} fmt={fmt} />}
                >
                  <Table.RowHeader bar={value && value / highest}>
                    {title}
                    {by && (
                      <>
                        {"\u2002"}
                        <span style={provider}>{by}</span>
                      </>
                    )}
                  </Table.RowHeader>
                  {MEASURES.map((field) => (
                    <Table.Cell key={field} numeric>
                      {cells[field](bucket) || <Missing t={t} />}
                    </Table.Cell>
                  ))}
                </Table.Row>
              );
            })}
          </Table.Body>
        </Table>
      ) : (
        <EmptyState
          size="compact"
          title={t(query ? "breakdown.empty.title" : "empty.title")}
          action={
            query && (
              <Button
                onClick={() => {
                  setFilter("");
                  input.current?.focus();
                }}
                variant="tertiary"
                size="sm"
              >
                {t("common.clearFilters")}
              </Button>
            )
          }
        />
      )}
    </PanelSection>
  );
}

/** What a bucket recorded, to the last digit. */
export function bucketFacts(
  bucket: UsageBucket,
  t: Translate,
  fmt: Formatters,
) {
  const { coverage, tokens, cost, estimated } = bucket;
  const amounts = (values: typeof cost) =>
    values
      .map(({ amount, currency }) => fmt.exactMoney(amount, currency))
      .join(" + ");
  const outOf = (part: number) =>
    `${fmt.count(part)}/${fmt.count(coverage.possible)}`;
  return [
    ...(cost.length ? [[t("fact.billedCost"), amounts(cost)] as const] : []),
    [
      t("fact.estimatedCost"),
      amounts(estimated) || t("cost.notReported"),
    ] as const,
    ...TOKENS.map((field) => {
      const value = tokens[field];
      return [
        tokenLabel(field, coverage, t),
        value === undefined ? t("cost.notReported") : fmt.count(value),
      ] as const;
    }),
    [t("fact.attempts"), fmt.count(coverage.possible)] as const,
    [t("fact.usageRecorded"), outOf(coverage.reported)] as const,
    [
      t("fact.pricedAttempts"),
      outOf(coverage.estimated + coverage.priced),
    ] as const,
  ];
}

function Details({
  bucket,
  t,
  fmt,
}: {
  bucket: UsageBucket;
  t: Translate;
  fmt: Formatters;
}) {
  return <Facts values={bucketFacts(bucket, t, fmt)} />;
}
