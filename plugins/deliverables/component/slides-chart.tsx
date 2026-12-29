import { useState } from "react";
import type { Translate } from "@flame/component-sdk";
import {
  Button,
  Callout,
  DialogPresence,
  FormDialog,
  type FormDialogProps,
  Notice,
  NumberMatrix,
  useNumberMatrix,
  ValueTable,
  useFocusReturn,
} from "@flame/ui";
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
      <ValueTable
        label={t("changes.chart")}
        style={{ maxHeight: "16rem" }}
        rows={data.categories.map((_, point) => point)}
        rowKey={String}
        missingLabel={t("slides.chart.missing")}
        columns={[
          {
            label: t("slides.chart.category"),
            isRowHeader: true,
            value: (point) =>
              data.categories[point] ||
              t("slides.chart.categoryNumber", { number: point + 1 }),
          },
          ...data.series.map(({ name, values }, index) => ({
            label: name || t("slides.chart.series", { number: index + 1 }),
            numeric: true,
            value: (point: number) => values[point],
          })),
        ]}
      />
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
  const matrix = useNumberMatrix({
    rows: data.categories,
    columns: data.series,
  });
  const writable = editable && !changed;
  const apply = () => {
    if (!writable) return;
    const next = matrix.read();
    if (!next) return;
    onCommit({ categories: next.rows, series: next.columns });
    onClose();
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
      <NumberMatrix
        field={matrix}
        label={t("changes.chart")}
        labels={{
          corner: t("slides.chart.category"),
          column: (number) => t("slides.chart.series", { number }),
          row: (number) => t("slides.chart.categoryNumber", { number }),
          invalid: t("slides.chart.invalid"),
        }}
        maxLength={{
          column:
            chartDataSchema.shape.series.element.shape.name.maxLength ??
            undefined,
          row: chartDataSchema.shape.categories.element.maxLength ?? undefined,
        }}
        readOnly={!writable}
      />
    </FormDialog>
  );
}
