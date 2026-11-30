import { useEffect, useMemo, useState } from "react";
import {
  bindOperations,
  failureText,
  mutationSettlementIsUnknown,
  useTranslator,
  watchRuntimeTopics,
  type PluginComponentProps,
} from "@flame/component-sdk";
import { projectNumber } from "@frame/sdk/json";
import type { MutationPromise } from "@flame/runtime-client";
import {
  Button,
  Disclosure,
  FormActions,
  FormField,
  Metadata,
  Panel,
  PanelSection,
  PanelTitle,
  Select,
  TextField,
} from "@flame/ui";
import {
  CAPABILITY_JSON,
  type MethodInputs,
  type MethodOutputs,
} from "../package/io.github.tangerg.flame/contracts/methods.generated";
import { SalesResult } from "./result";

const listSales = "flame.analysis/list-sales.v1";
const importSales = "flame.analysis/import-sales.v1";
const runSales = "flame.analysis/run-sales.v1";
const listResults = "flame.analysis/list-sales-results.v1";
const readResult = "flame.analysis/read-sales-result.v1";
const en = {
  title: "Sales analysis",
  choose: "Open a Project to import and analyze sales CSV data.",
  data: "Sales data",
  dataset: "Dataset",
  file: "Sales CSV",
  newDataset: "Import as a new dataset",
  replace: "Create a new revision of this dataset",
  run: "Calculate",
  basisPoints: "Cost scenario (basis points, 10000 = recorded cost)",
  heading: "date,revenue_usd,refund_usd,cost_usd",
  quality: "Data quality",
  qualityCount: "{{rows}} valid records · {{excluded}} excluded",
  resultList: "Recent results",
  current: "Current result",
  historical: "Historical result",
  draft: "The displayed result uses different scenario parameters.",
  generating: "Calculating…",
  recover: "Recover original command",
  size: "Select a UTF-8 CSV no larger than 64 KiB.",
  month: "Month",
  total: "Total",
  counts: "Records",
  revenue: "Revenue",
  refund: "Refunds",
  cost: "Recorded cost",
  scenarioCost: "Scenario cost",
  margin: "Scenario margin",
  definition: "Calculation details",
  source: "Delivery reference",
  useReference:
    "Paste this reference into Deliverables to publish this result.",
};
const zh: typeof en = {
  title: "销售分析",
  choose: "打开一个项目以导入并分析销售 CSV。",
  data: "销售数据",
  dataset: "数据集",
  file: "销售 CSV 文件",
  newDataset: "导入为新数据集",
  replace: "创建此数据集的新修订",
  run: "计算",
  basisPoints: "成本情景（基点，10000 为账面成本）",
  heading: "date,revenue_usd,refund_usd,cost_usd",
  quality: "数据质量",
  qualityCount: "{{rows}} 条有效记录 · 排除 {{excluded}} 条",
  resultList: "最近的结果",
  current: "当前结果",
  historical: "历史结果",
  draft: "显示的结果基于另一组情景参数。",
  generating: "正在计算…",
  recover: "恢复原命令",
  size: "请选择不超过 64 KiB 的 UTF-8 CSV 文件。",
  month: "月份",
  total: "合计",
  counts: "记录数",
  revenue: "收入",
  refund: "退款",
  cost: "账面成本",
  scenarioCost: "情景成本",
  margin: "情景利润",
  definition: "计算依据",
  source: "交付引用",
  useReference: "将此引用粘贴到专业成果交付中来发布此结果。",
};
const catalogs = { en, zh };

export function SalesAnalysis(props: PluginComponentProps) {
  const [target, setTarget] = useState(props.context.project?.id ?? "");
  useEffect(
    () => props.context.views?.subscribeTarget(setTarget),
    [props.context.views],
  );
  const [project, resultId] = target.split("/");
  const t = useTranslator(catalogs, props.locale);
  return (
    <Panel label={t("title")} header={<PanelTitle>{t("title")}</PanelTitle>}>
      {project ? (
        <ProjectSales
          key={target}
          {...props}
          project={project}
          initialResult={resultId}
        />
      ) : (
        <Metadata>{t("choose")}</Metadata>
      )}
    </Panel>
  );
}

function ProjectSales({
  context,
  locale,
  project,
  initialResult,
}: PluginComponentProps & { project: string; initialResult?: string }) {
  const t = useTranslator(catalogs, locale);
  const installation = context.binding!.installationId;
  const operations = useMemo(
    () =>
      bindOperations<MethodInputs, MethodOutputs>(context, CAPABILITY_JSON, {
        scope: "installation",
        reference: installation,
      }),
    [context, installation],
  );
  const [datasets, setDatasets] = useState<MethodOutputs[typeof listSales]>([]);
  const [recent, setRecent] = useState<MethodOutputs[typeof listResults]>([]);
  const [view, setView] = useState<MethodOutputs[typeof readResult]>();
  const [selection, setSelection] = useState("");
  const [opened, setOpened] = useState(initialResult);
  const [draft, setDraft] = useState<string>();
  const [file, setFile] = useState<File>();
  const [refresh, setRefresh] = useState(0);
  const [pending, setPending] = useState<"import" | "calculate">();
  const [error, setError] = useState<string>();
  const [retry, setRetry] = useState<() => void>();
  const datasetId =
    selection || view?.result.dataset.datasetId || datasets[0]?.datasetId;
  const dataset = datasets.find((item) => item.datasetId === datasetId);
  const available = !pending && !retry;
  const setFailure = (cause: unknown) => setError(failureText(cause));
  const scenario =
    draft ?? String(view?.result.parameters.costBasisPoints ?? 10000);
  const costBasisPoints = Number(scenario);
  const validBasis =
    scenario.trim() &&
    Number.isInteger(costBasisPoints) &&
    costBasisPoints >= 0 &&
    costBasisPoints <= 20000;
  useEffect(() => {
    const controller = new AbortController();
    const signal = AbortSignal.any([controller.signal, context.signal]);
    void context
      .track(() =>
        watchRuntimeTopics(
          context.runtime,
          { topics: ["plugins.dataChanged"] },
          signal,
          () => setRefresh((value) => value + 1),
        ),
      )
      .catch((cause) => {
        if (!signal.aborted) setFailure(cause);
      });
    return () => controller.abort();
  }, [context]);
  useEffect(() => {
    const reader = new AbortController();
    const onFailure = (cause: unknown) => {
      if (!reader.signal.aborted) setFailure(cause);
    };
    void operations
      .query(listSales, { project }, reader.signal)
      .then((results) => {
        if (!reader.signal.aborted) setDatasets(results);
      }, onFailure);
    if (datasetId)
      void operations
        .query(listResults, { project, datasetId }, reader.signal)
        .then((results) => {
          if (!reader.signal.aborted) setRecent(results);
        }, onFailure);
    if (opened)
      void operations
        .query(readResult, { project, resultId: opened }, reader.signal)
        .then((result) => {
          if (!reader.signal.aborted) setView(result);
        }, onFailure);
    return () => reader.abort();
  }, [operations, project, datasetId, opened, refresh]);

  async function settle<T>(
    command: MutationPromise<T>,
    done: (result: T) => void,
    action: "import" | "calculate",
  ) {
    setPending(action);
    setError(undefined);
    setRetry(undefined);
    try {
      done(await command);
      setRefresh((value) => value + 1);
    } catch (cause) {
      setFailure(cause);
      if (mutationSettlementIsUnknown(cause))
        setRetry(() => () => {
          void settle(command.retry(), done, action);
        });
    } finally {
      setPending(undefined);
    }
  }
  async function importFile(replace: boolean) {
    if (!file || !available) return;
    if (file.size > 65536) {
      setError(t("size"));
      return;
    }
    setPending("import");
    try {
      const csv = new TextDecoder("utf-8", {
        fatal: true,
        ignoreBOM: true,
      }).decode(await file.arrayBuffer());
      await settle(
        operations.command(importSales, {
          project,
          csv,
          filename: file.name,
          datasetId:
            replace && dataset ? dataset.datasetId : crypto.randomUUID(),
          expectedRevision: replace && dataset ? dataset.revision : 0,
        }),
        (saved) => {
          setSelection(saved.datasetId);
          if (!replace) {
            setView(undefined);
            setOpened(undefined);
          }
        },
        "import",
      );
    } catch (cause) {
      setFailure(cause);
    } finally {
      setPending(undefined);
    }
  }

  return (
    <>
      {error && <p role="alert">{error}</p>}
      {retry && (
        <Button disabled={!!pending} onClick={retry}>
          {t("recover")}
        </Button>
      )}
      <PanelSection title={t("data")}>
        {datasets.length > 0 && (
          <FormField label={t("dataset")}>
            <Select
              label={t("dataset")}
              value={datasetId ?? null}
              disabled={!available}
              onValueChange={(id) => {
                setSelection(id);
                setOpened(undefined);
                setView(undefined);
                setRecent([]);
                setDraft(undefined);
              }}
              options={datasets.map((item) => ({
                value: item.datasetId,
                label: `${item.filename} · v${item.revision}`,
              }))}
            />
          </FormField>
        )}
        <FormField label={t("file")}>
          <input
            type="file"
            accept=".csv,text/csv"
            disabled={!available}
            onChange={(event) => setFile(event.target.files?.[0])}
          />
        </FormField>
        <Metadata>{t("heading")}</Metadata>
        <FormActions label={t("data")}>
          <Button
            disabled={!available || !file}
            onClick={() => void importFile(false)}
          >
            {t("newDataset")}
          </Button>
          {dataset && (
            <Button
              disabled={!available || !file}
              onClick={() => void importFile(true)}
            >
              {t("replace")}
            </Button>
          )}
        </FormActions>
        {dataset && (
          <>
            <Metadata>
              {t("qualityCount", {
                rows: projectNumber(dataset.rows),
                excluded: dataset.issues.length,
              })}
            </Metadata>
            {dataset.issues.length > 0 && (
              <Disclosure title={t("quality")}>
                <ul>
                  {dataset.issues.map((issue) => (
                    <li key={String(issue.line)}>
                      {String(issue.line)} · {issue.reason}
                    </li>
                  ))}
                </ul>
              </Disclosure>
            )}
            <FormField label={t("basisPoints")}>
              <TextField
                type="number"
                min={0}
                max={20000}
                step={1}
                value={scenario}
                disabled={!available}
                onChange={(event) => setDraft(event.target.value)}
              />
            </FormField>
            <Button
              variant="primary"
              pending={pending === "calculate"}
              disabled={
                !available || !validBasis || projectNumber(dataset.rows) === 0
              }
              onClick={() => {
                void settle(
                  operations.command(runSales, {
                    project,
                    datasetId: dataset.datasetId,
                    revision: dataset.revision,
                    parameters: { costBasisPoints },
                  }),
                  (result) => {
                    setView(undefined);
                    setOpened(result.id);
                  },
                  "calculate",
                );
              }}
            >
              {pending === "calculate" ? t("generating") : t("run")}
            </Button>
          </>
        )}
      </PanelSection>
      {recent.length > 0 && (
        <PanelSection title={t("resultList")}>
          <Select
            label={t("resultList")}
            value={opened ?? null}
            onValueChange={(id) => {
              setView(undefined);
              setOpened(id);
            }}
            options={recent.map((result) => ({
              value: result.id,
              label: `v${result.datasetRevision} · ${result.parameters.costBasisPoints} · ${new Date(result.finishedAt).toLocaleString(locale)}`,
            }))}
          />
        </PanelSection>
      )}
      {view && (
        <SalesResult
          view={view}
          project={project}
          installation={installation}
          locale={locale}
          draft={costBasisPoints}
          t={t}
        />
      )}
    </>
  );
}
