import { useTranslator } from "@flame/component-sdk";
import { SalesResult } from "../../../plugins/analysis/component/result";
import { salesMessages } from "../../../plugins/analysis/component/messages";
import type { ReadSalesResultV1Output } from "../../../plugins/analysis/package/io.github.tangerg.flame/contracts/methods.generated";
import type { LabExampleProps } from "./story";

const recorded: ReadSalesResultV1Output = {
  current: true,
  result: {
    id: "sample-sales-result",
    finishedAt: "2026-10-03T08:00:00Z",
    dataset: {
      datasetId: "sample-sales",
      filename: "Quarterly industrial equipment sales · 华北工业设备季度销售.csv",
      revision: 2,
      rows: 29,
      issues: [],
      sha256: "a".repeat(64),
    },
    definition: {
      digest: "b".repeat(64),
      engine: "SQLite",
      units: "USD cents",
      rounding: "Scenario cost is rounded per record.",
      excluded: "Invalid input records are excluded.",
      sql: "SELECT month, SUM(revenue_cents) FROM sales GROUP BY month",
    },
    parameters: { costBasisPoints: 12_500 },
    months: [
      {
        month: "2026-01",
        rows: 18,
        revenue: 124_500,
        refund: 2_300,
        cost: 56_000,
        scenarioCost: 70_000,
        scenarioMargin: 52_200,
      },
      {
        month: "2026-02",
        rows: 11,
        revenue: 89_900,
        refund: 1_200,
        cost: 40_000,
        scenarioCost: 50_000,
        scenarioMargin: 38_700,
      },
    ],
    totals: {
      rows: 29,
      revenue: 214_400,
      refund: 3_500,
      cost: 96_000,
      scenarioCost: 120_000,
      scenarioMargin: 90_900,
    },
  },
};

export function SalesExample({ locale }: LabExampleProps) {
  const t = useTranslator(salesMessages, locale);
  return (
    <SalesResult
      view={recorded}
      locale={locale}
      project="sample-project"
      installation="sample-analysis"
      draft={12_500}
      t={t}
    />
  );
}
