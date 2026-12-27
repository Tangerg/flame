import { useState } from "react";
import type { Translate } from "@flame/component-sdk";
import {
  Button,
  Callout,
  DialogPresence,
  FormDialog,
  type FormDialogProps,
  FormField,
  Input,
  Notice,
  Table,
  useFocusReturn,
} from "@flame/ui";
import * as token from "@flame/ui/tokens.stylex";
import { chartDataSchema, type ChartData } from "../contracts/content";
import type { ElementView } from "../contracts/layouts";
import { same } from "./live-draft";

export function ChartFields({
  chart,
  editable,
  onCommit,
  t,
}: {
  chart: NonNullable<ElementView["chart"]>;
  editable: boolean;
  onCommit(data: ChartData): void;
  t: Translate;
}) {
  const { data } = chart;
  const [editing, setEditing] = useState<ChartData>();
  const { openedFrom, finalFocus } = useFocusReturn();
  const mixed = chart.workbook === "mixed";
  return (
    <>
      <Table label={t("changes.chart")} style={{ maxHeight: "16rem" }}>
        <Table.Header>
          <Table.Column isRowHeader>{t("slides.chart.category")}</Table.Column>
          {data.series.map(({ name }, index) => (
            <Table.Column numeric key={index}>
              {name || t("slides.chart.series", { number: index + 1 })}
            </Table.Column>
          ))}
        </Table.Header>
        <Table.Body>
          {data.categories.map((category, point) => (
            <Table.Row key={point}>
              <Table.RowHeader>
                {category ||
                  t("slides.chart.categoryNumber", { number: point + 1 })}
              </Table.RowHeader>
              {data.series.map(({ values }, index) => (
                <Table.Cell numeric key={index}>
                  {values[point] ?? "–"}
                </Table.Cell>
              ))}
            </Table.Row>
          ))}
        </Table.Body>
      </Table>
      {mixed ? (
        <Callout kind="note">{t("slides.chart.mixed")}</Callout>
      ) : (
        <Button
          variant="tertiary"
          disabled={!editable}
          onClick={(event) => {
            openedFrom(event.currentTarget);
            setEditing(data);
          }}
        >
          {t("slides.chart.edit")}
        </Button>
      )}
      <DialogPresence>
        {editing && (
          <ChartDialog
            data={editing}
            finalFocus={finalFocus}
            changed={mixed || (data !== editing && !same(data, editing))}
            editable={editable}
            onCommit={onCommit}
            onClose={() => setEditing(undefined)}
            t={t}
          />
        )}
      </DialogPresence>
    </>
  );
}

function ChartDialog({
  data,
  finalFocus,
  changed,
  editable,
  onCommit,
  onClose,
  t,
}: {
  data: ChartData;
  finalFocus: FormDialogProps["finalFocus"];
  changed: boolean;
  editable: boolean;
  onCommit(data: ChartData): void;
  onClose(): void;
  t: Translate;
}) {
  const [grid, setGrid] = useState(() => ({
    categories: data.categories,
    names: data.series.map((series) => series.name),
    values: data.series.map((series) =>
      series.values.map((value) => (value === null ? "" : String(value))),
    ),
  }));
  const [checked, setChecked] = useState(false);
  const writable = editable && !changed;
  const values = grid.values.map((series) =>
    series.map((value) => (value.trim() === "" ? null : Number(value))),
  );
  const invalid = (value: number | null | undefined) =>
    value !== null && !Number.isFinite(value);
  const apply = () => {
    if (!writable) return;
    if (values.some((series) => series.some(invalid))) {
      setChecked(true);
      return;
    }
    onCommit({
      categories: grid.categories,
      series: grid.names.map((name, index) => ({
        name,
        values: values[index]!,
      })),
    });
    onClose();
  };
  const cell = {
    padding: "2px 4px",
    minWidth: "7rem",
    verticalAlign: "top",
    fontWeight: token.weight.regular,
  };
  return (
    <FormDialog
      open
      resumeOnShow
      finalFocus={finalFocus}
      size="lg"
      title={t("slides.chart.edit")}
      submitLabel={t("slides.chart.apply")}
      cancelLabel={t("common.cancel")}
      disabled={!writable}
      feedback={
        changed && <Notice status="warning">{t("slides.chart.changed")}</Notice>
      }
      onSubmit={apply}
      onClose={onClose}
    >
      <div style={{ overflowX: "auto" }}>
        <table
          aria-label={t("changes.chart")}
          style={{ width: "100%", borderCollapse: "collapse" }}
        >
          <thead>
            <tr>
              <th
                scope="col"
                style={{
                  ...cell,
                  verticalAlign: "middle",
                  textAlign: "start",
                  paddingInlineStart: `calc(4px + ${token.space.s3})`,
                }}
              >
                {t("slides.chart.category")}
              </th>
              {grid.names.map((name, series) => (
                <th key={series} scope="col" style={cell}>
                  <Input
                    fullWidth
                    aria-label={t("slides.chart.series", {
                      number: series + 1,
                    })}
                    maxLength={
                      chartDataSchema.shape.series.element.shape.name
                        .maxLength ?? undefined
                    }
                    value={name}
                    onChange={(event) => {
                      const names = [...grid.names];
                      names[series] = event.target.value;
                      setGrid({ ...grid, names });
                    }}
                    readOnly={!writable}
                  />
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {grid.categories.map((category, point) => (
              <tr key={point}>
                <th scope="row" style={cell}>
                  <Input
                    fullWidth
                    aria-label={t("slides.chart.categoryNumber", {
                      number: point + 1,
                    })}
                    maxLength={
                      chartDataSchema.shape.categories.element.maxLength ??
                      undefined
                    }
                    value={category}
                    onChange={(event) => {
                      const categories = [...grid.categories];
                      categories[point] = event.target.value;
                      setGrid({ ...grid, categories });
                    }}
                    readOnly={!writable}
                  />
                </th>
                {grid.values.map((series, index) => (
                  <td key={index} style={cell}>
                    <FormField
                      error={
                        checked && invalid(values[index]?.[point])
                          ? t("slides.chart.invalid")
                          : undefined
                      }
                    >
                      <Input
                        fullWidth
                        inputMode="decimal"
                        aria-label={`${grid.names[index] || t("slides.chart.series", { number: index + 1 })} · ${category || t("slides.chart.categoryNumber", { number: point + 1 })}`}
                        value={series[point]}
                        onChange={(event) => {
                          const values = [...grid.values];
                          values[index] = [...series];
                          values[index]![point] = event.target.value;
                          setGrid({ ...grid, values });
                        }}
                        readOnly={!writable}
                      />
                    </FormField>
                  </td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </FormDialog>
  );
}
