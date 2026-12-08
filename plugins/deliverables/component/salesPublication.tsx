import { useEffect, useMemo, useState } from "react";
import { bindOperations, failureText } from "@flame/component-sdk";
import {
  Button,
  Disclosure,
  FormActions,
  FormField,
  Metadata,
  Select,
  TextArea,
  ListBox,
  Input,
} from "@flame/ui";
import { METHODS } from "../contracts/methods";
import {
  publishSales,
  readSalesResult,
  salesProcessing,
  salesDependency,
  salesSourceFromURI,
} from "../contracts/sales";
import type {
  MethodInputs,
  MethodOutputs,
} from "../contracts/analysis.generated";
import type { DocumentRead } from "./types";
import type { DeliverablesState } from "./useDeliverables";

const en = {
  title: "Publish a sales analysis",
  source: "Paste the delivery reference from Sales analysis",
  documentTitle: "Deliverable title",
  format: "Format",
  create: "Create from result",
  update: "Update this publication",
  open: "Open original sales result",
  invalid: "Enter a valid reference and deliverable title.",
  checking: "Checking the retained calculation",
  current: "Calculation is current",
  historical: "Calculation needs an update",
  unavailable: "Calculation status is unavailable",
};
const zh: typeof en = {
  title: "发布销售分析",
  source: "粘贴销售分析中的交付引用",
  documentTitle: "成果标题",
  format: "格式",
  create: "从结果创建",
  update: "更新这份成果",
  open: "打开原始销售分析结果",
  invalid: "请输入有效的交付引用和成果标题。",
  checking: "正在核对引用的计算",
  current: "引用的计算为当前结果",
  historical: "引用的计算待更新",
  unavailable: "暂时无法核对引用的计算",
};

export function SalesPublication({
  state,
  document,
  reading: readingDocument,
  locale,
}: {
  state: DeliverablesState;
  document?: DocumentRead;
  reading: boolean;
  locale: string;
}) {
  const { context, signal } = state;
  const t = locale.startsWith("zh") ? zh : en;
  const [available, setAvailable] = useState(false);
  const [reference, setReference] = useState("");
  const [title, setTitle] = useState("");
  const [format, setFormat] = useState<"docx" | "xlsx">("xlsx");
  const [error, setError] = useState<string>();
  const [check, setCheck] = useState<{
    revision: string;
    state: "current" | "historical" | "unavailable";
  }>();
  const original = useMemo(
    () =>
      document?.revision.provenance.sources
        .map((source) => salesSourceFromURI(source.uri))
        .find((source) => source !== undefined),
    [document],
  );
  const revision = document?.revision.id;
  useEffect(() => {
    const owner = context.binding;
    if (!owner || (readingDocument && !original)) return;
    const reader = new AbortController();
    const reading = AbortSignal.any([signal, reader.signal]);
    setCheck(undefined);
    void context
      .track(() =>
        context.runtime.plugins.resolveRequirements(
          {
            installationId: owner.installationId,
            digest: owner.digest,
            contribution: owner.contribution,
          },
          reading,
        ),
      )
      .then(async (result) => {
        if (reading.aborted) return;
        const providers =
          result.data.find(({ id }) => id === salesDependency)?.bindings ?? [];
        setAvailable(providers.length > 0);
        if (!original || !revision) return;
        const binding = providers.find(
          ({ installationId }) => installationId === original.installationId,
        );
        if (!binding) {
          setCheck({ revision, state: "unavailable" });
          return;
        }
        const sales = bindOperations<MethodInputs, MethodOutputs>(
          { ...context, binding },
          binding.contract,
          { scope: "installation", reference: binding.installationId },
        );
        const view = await sales.query(
          readSalesResult,
          { project: original.project, resultId: original.resultId },
          reading,
        );
        if (!reading.aborted)
          setCheck({
            revision,
            state: view.current ? "current" : "historical",
          });
      })
      .catch((cause) => {
        if (reading.aborted) return;
        if (original && revision) setCheck({ revision, state: "unavailable" });
        else setError(failureText(cause));
      });
    return () => reader.abort();
  }, [context, original, readingDocument, revision, signal]);
  const retained = salesProcessing.safeParse(
    document?.processingJSON ? JSON.parse(document.processingJSON) : undefined,
  );
  const basis = retained.data?.salesAnalysis;
  const selectedFormat = document?.revision.format;
  const update =
    document &&
    basis &&
    document.document.head === document.revision.id &&
    (selectedFormat === "docx" || selectedFormat === "xlsx")
      ? {
          format: selectedFormat,
          update: {
            id: document.document.id,
            expectedRevision: document.revision.id,
          },
        }
      : undefined;

  async function submit(updating: boolean) {
    const target = updating ? update : { format, title: title.trim() };
    if (!target || state.blocked) return;
    setError(undefined);
    let source: unknown;
    try {
      source = JSON.parse(reference);
    } catch (cause) {
      if (!(cause instanceof SyntaxError)) throw cause;
      setError(t.invalid);
      return;
    }
    const input = publishSales.safeParse({ ...target, source });
    if (
      !input.success ||
      (context.project && input.data.source.project !== context.project.id)
    ) {
      setError(t.invalid);
      return;
    }
    const selection = state.selection;
    await state.run(METHODS.publishSales, input.data, (revision) =>
      state.selectRevision(revision, selection),
    );
  }
  if ((readingDocument && !original) || (!available && !original && !error))
    return null;
  return (
    <Disclosure>
      <Disclosure.Heading>
        <Disclosure.Trigger>
          {t.title}
          <Disclosure.Indicator />
        </Disclosure.Trigger>
      </Disclosure.Heading>
      <Disclosure.Content>
        <Disclosure.Body>
          {original && (
            <Metadata role="status">
              {
                t[
                  check?.revision === revision && check
                    ? check.state
                    : "checking"
                ]
              }
            </Metadata>
          )}
          {available && (!readingDocument || update) && (
            <>
              <FormField label={t.source}>
                <TextArea
                  value={reference}
                  rows={2}
                  onChange={(event) => setReference(event.target.value)}
                />
              </FormField>
              {!readingDocument && (
                <>
                  <FormField label={t.documentTitle}>
                    <Input
                      value={title}
                      onChange={(event) => setTitle(event.target.value)}
                    />
                  </FormField>
                  <FormField label={t.format}>
                    <Select
                      value={format}
                      onValueChange={(value) =>
                        setFormat(value === "xlsx" ? "xlsx" : "docx")
                      }
                      items={[
                        { value: "xlsx", label: "Excel (.xlsx)" },
                        { value: "docx", label: "Word (.docx)" },
                      ]}
                    >
                      <Select.Trigger aria-label={t.format}>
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
                </>
              )}
              <FormActions label={t.title}>
                {!readingDocument && (
                  <Button
                    disabled={
                      !reference.trim() || !title.trim() || state.blocked
                    }
                    onClick={() => void submit(false)}
                    variant="ghost"
                  >
                    {t.create}
                  </Button>
                )}
                {update && (
                  <Button
                    disabled={!reference.trim() || state.blocked}
                    onClick={() => void submit(true)}
                    variant="ghost"
                  >
                    {t.update}
                  </Button>
                )}
              </FormActions>
            </>
          )}
          {original && context.views?.openRelated && (
            <Button
              onClick={(event) => {
                void context.views!.openRelated!(
                  salesDependency,
                  original.installationId,
                  "sales-analysis",
                  original.project + "/" + original.resultId,
                  event.currentTarget,
                ).catch((cause) => {
                  if (!signal.aborted) setError(failureText(cause));
                });
              }}
              variant="ghost"
            >
              {t.open}
            </Button>
          )}
          {error && <Metadata role="alert">{error}</Metadata>}
        </Disclosure.Body>
      </Disclosure.Content>
    </Disclosure>
  );
}
