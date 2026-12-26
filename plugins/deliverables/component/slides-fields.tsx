import { useEffect, useState } from "react";
import { type Translate } from "@flame/component-sdk";
import {
  Button,
  Callout,
  Form,
  FormField,
  FormRow,
  RecordGroup,
  TextArea,
  Input,
} from "@flame/ui";
import * as token from "@flame/ui/tokens.stylex";
import { frameSchema, type ChartData, type Frame } from "../contracts/content";
import { type ElementView } from "../contracts/layouts";
import { EMU_PER_INCH, inches } from "./slides-presentation";

export function FrameFields({
  frame,
  editable,
  onCommit,
  t,
}: {
  frame: Frame;
  editable: boolean;
  onCommit(frame: Frame): void;
  t: Translate;
}) {
  const [edited, setEdited] = useState<Partial<Record<keyof Frame, string>>>(
    {},
  );
  const [checked, setChecked] = useState(false);
  useEffect(() => {
    setEdited({});
    setChecked(false);
  }, [frame.x, frame.y, frame.width, frame.height]);
  const next = { ...frame };
  const errors = new Set<keyof Frame>();
  const fields = ["x", "y", "width", "height"] as const;
  for (const field of fields) {
    const text = edited[field];
    if (text === undefined || text === inches(frame[field])) continue;
    const value = Math.round(Number(text) * EMU_PER_INCH);
    if (!text.trim() || !frameSchema.shape[field].safeParse(value).success)
      errors.add(field);
    else next[field] = value;
  }
  function commit() {
    setChecked(true);
    if (
      editable &&
      !errors.size &&
      fields.some((field) => next[field] !== frame[field])
    )
      onCommit(next);
  }
  const control = (field: keyof Frame) => (
    <FormField
      label={t(`slides.frame.${field}`)}
      error={
        checked && errors.has(field)
          ? t(
              field === "width" || field === "height"
                ? "slides.frame.extent"
                : "slides.frame.invalid",
            )
          : undefined
      }
    >
      <Input
        type="number"
        step="0.01"
        inputMode="decimal"
        value={edited[field] ?? inches(frame[field])}
        onChange={(event) =>
          setEdited({ ...edited, [field]: event.target.value })
        }
        onBlur={commit}
        onKeyDown={(event) => {
          if (event.key === "Enter" && !event.nativeEvent.isComposing) {
            event.preventDefault();
            commit();
          }
        }}
        readOnly={!editable}
      />
    </FormField>
  );
  return (
    <RecordGroup>
      <FormRow>
        {control("x")}
        {control("y")}
      </FormRow>
      <FormRow>
        {control("width")}
        {control("height")}
      </FormRow>
    </RecordGroup>
  );
}

export function RunField({
  label: title,
  text,
  editable,
  onCommit,
}: {
  label: string;
  text: string;
  editable: boolean;
  onCommit(text: string): void;
}) {
  const [value, setValue] = useState(text);
  useEffect(() => setValue(text), [text]);
  return (
    <FormField label={title}>
      <TextArea
        rows={1}
        value={value}
        onChange={(event) => setValue(event.target.value)}
        onBlur={() => {
          if (value !== text) onCommit(value);
        }}
        readOnly={!editable}
      />
    </FormField>
  );
}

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
  const source = (data: ChartData) => ({
    categories: [...data.categories],
    names: data.series.map((series) => series.name),
    values: data.series.map((series) =>
      series.values.map((value) => (value === null ? "" : String(value))),
    ),
  });
  const [grid, setGrid] = useState(() => source(chart.data));
  const [checked, setChecked] = useState(false);
  useEffect(() => {
    setGrid(source(chart.data));
    setChecked(false);
  }, [chart.data]);
  const writable = editable && chart.workbook !== "mixed";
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
    setChecked(false);
    onCommit({
      categories: grid.categories,
      series: grid.names.map((name, index) => ({
        name,
        values: values[index]!,
      })),
    });
  };
  const cell = {
    padding: "2px 4px",
    minWidth: "5rem",
    fontWeight: token.weight.regular,
  };
  return (
    <Form
      onSubmit={(event) => {
        event.preventDefault();
        apply();
      }}
    >
      {chart.workbook === "mixed" && (
        <Callout kind="note">{t("slides.chart.mixed")}</Callout>
      )}
      <div style={{ overflowX: "auto" }}>
        <table style={{ width: "100%", borderCollapse: "collapse" }}>
          <thead>
            <tr>
              <th
                scope="col"
                style={{
                  ...cell,
                  textAlign: "start",
                  // The categories below start inside their fields.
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
                  <td key={index} style={{ ...cell, verticalAlign: "top" }}>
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
                        aria-label={`${grid.names[index]} · ${category}`}
                        value={series[point]}
                        onChange={(event) => {
                          const values = grid.values.map((entry) => [...entry]);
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
      <Button type="submit" disabled={!writable} variant="tertiary">
        {t("slides.chart.apply")}
      </Button>
    </Form>
  );
}
