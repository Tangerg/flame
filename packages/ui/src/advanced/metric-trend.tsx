import { X } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { useRef, type ReactNode } from "react";
import { Icon } from "../basic/font-scale";
import { Plot } from "./plot";
import type { PlotData, PlotRow } from "./plot-layout";
import { MissingValue, RecordMeta } from "../basic/records";
import { StatSwitch } from "./stat-switch";
import { layout, space } from "../tokens.stylex";
import { Tooltip } from "../basic/tooltip";

const styles = stylex.create({
  header: {
    display: "grid",
    gridTemplateColumns: "minmax(0, 1fr)",
    gap: layout.contentGap,
  },
  withPlot: { marginBlockEnd: layout.contentGap },
  clear: {
    display: "inline-flex",
    marginBlock: `calc(-1 * ${space.s1})`,
  },
});

export interface MetricTrendProps<Value extends string, Row extends PlotRow> {
  label: string;
  labels: {
    metrics: string;
    plot: string;
    clear: string;
    missing: string;
    navigate: string;
  };
  plot: PlotData<Row>;
  value: Value;
  onValueChange(value: Value): void;
  selectedKey?: string;
  onSelectionChange(key: string | null): void;
  readout(row: Row | undefined): {
    summary: ReactNode;
    metrics: readonly {
      value: Value;
      label: string;
      figure: ReactNode;
      disabled?: boolean;
    }[];
  };
}

export function MetricTrend<Value extends string, Row extends PlotRow>({
  label,
  labels,
  plot,
  value,
  onValueChange,
  selectedKey,
  onSelectionChange,
  readout,
}: MetricTrendProps<Value, Row>) {
  const chosen = useRef<HTMLButtonElement>(null);
  const showPlot = plot.rows.length > 1;
  function header(row: Row | undefined) {
    const { summary, metrics } = readout(row);
    return (
      <div {...stylex.props(styles.header, showPlot && styles.withPlot)}>
        <RecordMeta>
          {summary}
          {selectedKey !== undefined && (
            <span {...stylex.props(styles.clear)}>
              <Tooltip.Button
                aria-label={labels.clear}
                onClick={() => {
                  onSelectionChange(null);
                  chosen.current?.focus();
                }}
                variant="ghost"
                isIconOnly
                size="sm"
              >
                <Icon glyph={X} />
              </Tooltip.Button>
            </span>
          )}
        </RecordMeta>
        <StatSwitch
          aria-label={labels.metrics}
          value={value}
          onValueChange={onValueChange}
        >
          {metrics.map((metric) => (
            <StatSwitch.Item
              key={metric.value}
              ref={metric.value === value ? chosen : undefined}
              value={metric.value}
              label={metric.label}
              disabled={metric.disabled}
            >
              {metric.figure ?? <MissingValue label={labels.missing} />}
            </StatSwitch.Item>
          ))}
        </StatSwitch>
      </div>
    );
  }
  return (
    <section aria-label={label} data-slot="metric-trend">
      {showPlot ? (
        <Plot
          {...plot}
          label={labels.plot}
          labels={labels}
          readout={header}
          selectedKey={selectedKey}
          onSelectionChange={onSelectionChange}
        />
      ) : (
        header(plot.rows.find((row) => row.key === selectedKey))
      )}
    </section>
  );
}
