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
  ListBox,
  Input,
} from "@flame/ui";
import {
  CAPABILITY_JSON,
  type MethodInputs,
  type MethodOutputs,
} from "../package/io.github.tangerg.flame/contracts/methods.generated";
import { SalesResult } from "./result";
import { salesMessages } from "./messages";

const listSales = "flame.analysis/list-sales.v1";
const importSales = "flame.analysis/import-sales.v1";
const runSales = "flame.analysis/run-sales.v1";
const listResults = "flame.analysis/list-sales-results.v1";
const readResult = "flame.analysis/read-sales-result.v1";

export function SalesAnalysis(props: PluginComponentProps) {
  const [target, setTarget] = useState(props.context.project?.id ?? "");
  useEffect(
    () => props.context.views?.subscribeTarget(setTarget),
    [props.context.views],
  );
  const [project, resultId] = target.split("/");
  const t = useTranslator(salesMessages, props.locale);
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
  const t = useTranslator(salesMessages, locale);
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
        <Button disabled={!!pending} onClick={retry} variant="ghost">
          {t("recover")}
        </Button>
      )}
      <PanelSection title={t("data")}>
        {datasets.length > 0 && (
          <FormField label={t("dataset")}>
            <Select
              placeholder={t("dataset")}
              value={datasetId ?? null}
              disabled={!available}
              onValueChange={(id) => {
                if (id === null) return;
                setSelection(id);
                setOpened(undefined);
                setView(undefined);
                setRecent([]);
                setDraft(undefined);
              }}
              items={datasets.map((item) => ({
                value: item.datasetId,
                label: `${item.filename} · v${item.revision}`,
              }))}
            >
              <Select.Trigger aria-label={t("dataset")}>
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
            variant="ghost"
          >
            {t("newDataset")}
          </Button>
          {dataset && (
            <Button
              disabled={!available || !file}
              onClick={() => void importFile(true)}
              variant="ghost"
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
              <Disclosure>
                <Disclosure.Heading>
                  <Disclosure.Trigger>
                    {t("quality")}
                    <Disclosure.Indicator />
                  </Disclosure.Trigger>
                </Disclosure.Heading>
                <Disclosure.Content>
                  <Disclosure.Body>
                    <ul>
                      {dataset.issues.map((issue) => (
                        <li key={String(issue.line)}>
                          {String(issue.line)} · {issue.reason}
                        </li>
                      ))}
                    </ul>
                  </Disclosure.Body>
                </Disclosure.Content>
              </Disclosure>
            )}
            <FormField label={t("basisPoints")}>
              <Input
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
              variant="primary"
              isPending={pending === "calculate"}
            >
              {pending === "calculate" ? t("generating") : t("run")}
            </Button>
          </>
        )}
      </PanelSection>
      {recent.length > 0 && (
        <PanelSection title={t("resultList")}>
          <Select
            placeholder={t("resultList")}
            value={opened ?? null}
            onValueChange={(id) => {
              if (id === null) return;
              setView(undefined);
              setOpened(id);
            }}
            items={recent.map((result) => ({
              value: result.id,
              label: `v${result.datasetRevision} · ${result.parameters.costBasisPoints} · ${new Date(result.finishedAt).toLocaleString(locale)}`,
            }))}
          >
            <Select.Trigger aria-label={t("resultList")}>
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
