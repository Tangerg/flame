import { runtime } from "@flame/backend-sdk";
import {
  InvocationOrigin,
  canonicalJSON,
  type CallContext,
  type SetupContext,
} from "@flame/backend-sdk/mcp";
import { parseJSON, projectNumber } from "@frame/sdk/json";
import {
  readSalesResult,
  salesDependency,
  salesSourceURI,
  type SalesBasis,
  type SalesPublication,
  type SalesResult,
} from "../contracts/sales";
import type { MethodOutputs } from "../contracts/analysis.generated";
import type { Provenance } from "../contracts/capability";
import {
  inspectionSchema,
  type DocumentContent,
  type Inspection,
  type WorkbookContent,
} from "../contracts/content";
import { MAIN_PARTS } from "./formats/archive";
import { parseTextRunId } from "./formats/inspection";
import { refusal } from "./refusal";

export function salesReader(setup: SetupContext) {
  const providers = setup.contributions
    .find((contribution) => contribution.id === "deliverables")
    ?.requires.find(
      (dependency) => dependency.id === salesDependency,
    )?.bindings;
  return async (context: CallContext, source: SalesPublication["source"]) => {
    if (context.invocation?.origin !== InvocationOrigin.Human)
      throw refusal("not_allowed", "a person must publish sales analysis");
    const binding = providers?.find(
      (provider) => provider.installationId === source.installationId,
    );
    if (!binding)
      throw refusal(
        "analysis_not_found",
        "the selected sales analysis installation is unavailable",
      );
    const client = await runtime(context);
    const reply = await client.plugins.call(
      {
        route: {
          installationId: binding.installationId,
          contribution: binding.contribution,
          digest: binding.digest,
          contract: canonicalJSON(binding.contract),
          method: readSalesResult,
          target: { scope: "installation", reference: binding.installationId },
        },
        input: canonicalJSON({
          project: source.project,
          resultId: source.resultId,
        }),
      },
      { signal: context.signal },
    );
    if (reply.failure?.code === "not_found")
      throw refusal("analysis_not_found", reply.failure.message);
    if (reply.failure)
      throw new Error(
        `sales analysis refused the read: ${reply.failure.message}`,
      );
    if (reply.output === undefined)
      throw new Error("sales analysis omitted its retained result");
    const view = parseJSON(
      reply.output,
    ) as unknown as MethodOutputs[typeof readSalesResult];
    if (!view.current)
      throw refusal(
        "stale_analysis",
        "publish the current sales result for this dataset",
      );
    return view.result;
  };
}

const columns = [
  ["Records", "rows"],
  ["Revenue", "revenue"],
  ["Refunds", "refund"],
  ["Recorded cost", "cost"],
  ["Scenario cost", "scenarioCost"],
  ["Scenario margin", "scenarioMargin"],
] as const;
const usd = new Intl.NumberFormat("en-US", {
  style: "currency",
  currency: "USD",
});

export function salesTextChanges(
  generated: Inspection,
  prior: unknown,
  selected: unknown,
) {
  const priorRuns = new Map(
    inspectionSchema.parse(prior).items.map((item) => [item.id, item.text]),
  );
  const selectedRuns = new Map(
    inspectionSchema.parse(selected).items.map((item) => [item.id, item.text]),
  );
  return generated.items.flatMap(({ id, text }) => {
    const run = parseTextRunId(id);
    // The opening title belongs to the author. The sales template owns its later body runs.
    if (!run || run.part !== MAIN_PARTS.docx || run.index === 0) return [];
    const before = priorRuns.get(id);
    if (before === undefined || selectedRuns.get(id) !== before)
      throw refusal(
        "publication_changed",
        "a generated sales field changed in this Word revision",
      );
    return before === text
      ? []
      : [{ type: "replaceText", id, expect: before, text }];
  });
}

export function salesPublication(
  selected: SalesPublication,
  result: SalesResult,
  title: string,
): { contentJSON: string; basis: SalesBasis; provenance: Provenance } {
  const basis = { ...selected.source, datasetId: result.dataset.datasetId };
  const uri = salesSourceURI(selected.source);
  const input = `${result.dataset.filename} · v${result.dataset.revision} · SHA-256 ${result.dataset.sha256}`;
  const scenario = `Cost basis points: ${result.parameters.costBasisPoints}; excluded rows: ${result.dataset.issues.length}.`;
  const provenance: Provenance = {
    sources: [{ title: result.dataset.filename, uri, note: input }],
    assumptions: [
      scenario,
      result.definition.rounding,
      result.definition.excluded,
    ],
    units: result.definition.units,
    reproduction: `${result.definition.engine} · ${result.definition.digest}\n${result.definition.sql}`,
  };
  const row = (values: SalesResult["totals"]) =>
    columns.map(
      ([, key]) => projectNumber(values[key]) / (key === "rows" ? 1 : 100),
    );
  if (selected.format === "docx") {
    const totals = row(result.totals);
    const content: DocumentContent = {
      title,
      blocks: [
        { type: "paragraph", runs: [{ text: title }], heading: 1 },
        { type: "paragraph", runs: [{ text: input }] },
        { type: "paragraph", runs: [{ text: scenario }] },
        {
          type: "table",
          headers: ["Measure", "Total"],
          rows: columns.map(([label, name], index) => [
            label,
            name === "rows"
              ? String(totals[index])
              : usd.format(totals[index]!),
          ]),
        },
        {
          type: "paragraph",
          runs: [{ text: `Sales result: ${basis.resultId}` }],
        },
      ],
    };
    return { contentJSON: canonicalJSON(content), basis, provenance };
  }
  const monthRows = result.months.map((month) => [month.month, ...row(month)]);
  const values = [
    ["Month", ...columns.map(([label]) => label)],
    ...monthRows,
    ["Total", ...row(result.totals)],
    [input],
    [scenario],
    [`Sales result: ${basis.resultId}`],
  ];
  const end = 1 + monthRows.length;
  const content: WorkbookContent = {
    title,
    sheets: [
      {
        name: "Monthly sales",
        cells: values.flatMap((values, index) =>
          values.map((value, column) => ({
            address: String.fromCharCode(65 + column) + (index + 1),
            value:
              typeof value === "number"
                ? { type: "number", value }
                : { type: "string", value },
            ...(typeof value === "number" && column > 1
              ? { style: { numberFormat: '"$"#,##0.00' } }
              : {}),
          })),
        ),
        freezeRows: 1,
        columns: [
          { column: 1, width: 22 },
          ...columns.map((_, index) => ({ column: index + 2, width: 18 })),
        ],
        charts: [
          {
            title: "Scenario margin (USD)",
            type: "bar",
            categories: `A2:A${end}`,
            series: [{ name: "Scenario margin", values: `G2:G${end}` }],
            anchor: "I2",
          },
        ],
      },
    ],
  };
  return { contentJSON: canonicalJSON(content), basis, provenance };
}
