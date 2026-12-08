import * as stylex from "@stylexjs/stylex";
import {
  useEffect,
  useMemo,
  useRef,
  useState,
  type ComponentProps,
} from "react";
import {
  failureText,
  mutationSettlementIsUnknown,
  useTranslator,
  watchRuntimeTopics,
  type ComponentContext,
  type PluginComponentProps,
} from "@flame/component-sdk";
import { projectNumber, type JSONNumber } from "@frame/sdk/json";
import type { MutationPromise, Project } from "@flame/runtime-client";
import {
  Button,
  FormActions,
  FormField,
  Metadata,
  Panel,
  PanelSection,
  PanelTitle,
  RecordBody,
  RecordButton,
  RecordGroup,
  RecordSummary,
  Select,
  TextArea,
  handoffFocus,
  useCopy,
  ListBox,
  Input,
  vocab,
} from "@flame/ui";
import {
  type MethodInputs,
  type MethodOutputs,
} from "../package/io.github.tangerg.flame/contracts/methods.generated";
import { WorkReview } from "./work";
import {
  citationTarget,
  readResearchTarget,
  researchTarget,
  type Citation,
  type ResearchTarget,
} from "./researchTarget";
import { MaterialTable } from "./materialTable";
import { QuoteReview } from "./quoteReview";
import { ResearchInbox } from "./researchInbox";
import { WorkspaceInbox } from "./workInbox";
import {
  importMaterial,
  maxMaterialCodePoints,
  readMaterial,
  useResearchOperations,
  type ResearchOperations,
} from "./operations";
import {
  PDFImport,
  PDFPageActions,
  correctPDF,
  importPDF,
} from "./pdfMaterial";
import { en } from "./locales/en";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";
import { de } from "./locales/de";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";

const catalogs = { en, zh, "zh-TW": zhTW, de, es, fr, ja, ko };
const library = "flame.knowledgebase/list.v1";
const move = "flame.knowledgebase/move.v1";
const claims = "flame.knowledgebase/list-claims.v1";
const readClaim = "flame.knowledgebase/read-claim.v1";
const accept = "flame.knowledgebase/accept-claim.v1";
type Messages = ReturnType<typeof useTranslator>;
type ResearchArrival = { target: ResearchTarget; openingFocus: Element | null };
type RevisionRef = { id: string; revision?: JSONNumber };
type MaterialRequest = MethodInputs[typeof readMaterial];
type MaterialReading = {
  request?: MaterialRequest;
  first: string;
  last: string;
};

const noClaims: MethodOutputs[typeof claims] = [];

function sameRevision(row: RevisionRef, displayed: RevisionRef | undefined) {
  return (
    displayed?.id === row.id &&
    String(displayed.revision) === String(row.revision)
  );
}

function sameMaterialPage(
  request: MaterialRequest,
  displayed: MethodOutputs[typeof readMaterial],
) {
  return (
    sameRevision(request, displayed.document) &&
    String(request.page ?? 1) === String(displayed.page ?? 1)
  );
}

function useResearchRead<K extends typeof readClaim | typeof readMaterial>(
  operations: ResearchOperations,
  method: K,
  request: MethodInputs[K] | undefined,
  refresh: number,
  onError: (message: string) => void,
  matches: (request: MethodInputs[K], displayed: MethodOutputs[K]) => boolean,
) {
  const [read, setRead] = useState<{
    operations: ResearchOperations;
    refresh: number;
    request: MethodInputs[K];
    value: MethodOutputs[K];
  }>();
  // A link can pin the revision already shown by a latest read. The next
  // invalidation still revalidates it against the original provider.
  const displayed =
    request &&
    read?.operations === operations &&
    read.refresh === refresh &&
    (read.request === request || matches(request, read.value))
      ? read.value
      : undefined;
  useEffect(() => {
    if (!request || displayed) return;
    const reader = new AbortController();
    void operations.query(method, request, reader.signal).then(
      (value) => {
        if (!reader.signal.aborted)
          setRead({ operations, refresh, request, value });
      },
      (failure) => {
        if (!reader.signal.aborted) onError(failureText(failure));
      },
    );
    return () => reader.abort();
  }, [operations, method, request, refresh, onError, displayed]);
  return displayed;
}

export function WorkInbox({ context, locale }: PluginComponentProps) {
  const t = useTranslator(catalogs, locale);
  return <WorkspaceInbox context={context} t={t} />;
}

function CopySourceLink({
  context,
  target,
  label,
}: {
  context: ComponentContext;
  target: string;
  label: string;
}) {
  const reference = context.views?.reference(
    context.component.componentId,
    target,
  );
  const copy = useCopy(reference ?? "", label);
  return reference ? (
    <Button size="sm" variant="ghost" onClick={() => void copy()}>
      {label}
    </Button>
  ) : null;
}

export function ProjectResearch({ context, locale }: PluginComponentProps) {
  const t = useTranslator(catalogs, locale);
  const panel = useRef<HTMLElement>(null);
  const [arrival, setArrival] = useState<ResearchArrival>();
  const projectId = arrival?.target.project;
  const [read, setRead] = useState<{
    id: string;
    project?: Project;
    error?: string;
  }>();
  useEffect(
    () =>
      context.views?.subscribeTarget((value) => {
        const target = readResearchTarget(value);
        const active = panel.current?.ownerDocument.activeElement ?? null;
        setArrival(
          target && {
            target,
            openingFocus: panel.current?.contains(active) ? active : null,
          },
        );
      }),
    [context.views],
  );
  useEffect(() => {
    if (!projectId) return;
    const reader = new AbortController();
    void context
      .track(() =>
        context.runtime.projects.get(
          projectId,
          AbortSignal.any([reader.signal, context.signal]),
        ),
      )
      .then(
        (project) => {
          if (!reader.signal.aborted) setRead({ id: projectId, project });
        },
        (error) => {
          if (!reader.signal.aborted)
            setRead({ id: projectId, error: failureText(error) });
        },
      );
    return () => reader.abort();
  }, [context.runtime, context.signal, context.track, projectId]);
  const project = read?.id === projectId ? read?.project : undefined;

  return (
    <Panel
      ref={panel}
      label={t("title")}
      header={<PanelTitle>{t("title")}</PanelTitle>}
    >
      {project && arrival ? (
        <Research
          key={project.id}
          context={context}
          locale={locale}
          project={project}
          arrival={arrival}
          t={t}
        />
      ) : read?.id === projectId && read?.error ? (
        <p role="alert">{read.error}</p>
      ) : (
        <Metadata>{t(projectId ? "loading" : "chooseProject")}</Metadata>
      )}
    </Panel>
  );
}

function Research({
  context,
  locale,
  project,
  arrival,
  t,
}: {
  context: ComponentContext;
  locale: string;
  project: Project;
  arrival: ResearchArrival;
  t: Messages;
}) {
  const { target } = arrival;
  const operations = useResearchOperations(context);
  const scope = useMemo(() => ({ project: project.id }), [project.id]);
  const [workSelection, setWorkSelection] =
    useState<ComponentProps<typeof WorkReview>["selection"]>();
  const [sources, setSources] = useState<MethodOutputs[typeof library]>([]);
  const [loadedClaims, setLoadedClaims] =
    useState<MethodOutputs[typeof claims]>();
  const results = loadedClaims ?? noClaims;
  const [libraryReading, setLibraryReading] = useState<MaterialReading>({
    first: "1",
    last: "1",
  });
  const [citedReading, setCitedReading] = useState<MaterialReading>();
  const [opened, setOpened] = useState<MethodInputs[typeof readClaim]>();
  const [error, setError] = useState<string>();
  const [busy, setBusy] = useState(false);
  const [refresh, setRefresh] = useState(0);
  const [retry, setRetry] = useState<() => void>();
  const [file, setFile] = useState<File>();
  const fileControl = useRef<HTMLInputElement>(null);
  const [title, setTitle] = useState("");
  const [statement, setStatement] = useState("");
  const [reason, setReason] = useState("");
  const [citations, setCitations] = useState<Citation[]>([]);
  const [editing, setEditing] = useState<{ id: string; revision: number }>();
  useEffect(() => {
    if (target?.claim) {
      const request = { ...scope, id: target.claim, revision: target.revision };
      setOpened((current) =>
        sameRevision(request, current) ? current : request,
      );
    }
    if (target?.work) {
      const selection = { id: target.work, revision: target.revision };
      setWorkSelection((current) =>
        sameRevision(selection, current) ? current : selection,
      );
    }
    setCitedReading(
      target?.material
        ? {
            request: {
              ...scope,
              id: target.material,
              revision: target.revision,
              page: target.page ?? 1,
            },
            first: String(target.firstLine ?? 1),
            last: String(target.lastLine ?? target.firstLine ?? 1),
          }
        : undefined,
    );
  }, [scope, target]);
  const libraryDocument = useResearchRead(
    operations,
    readMaterial,
    libraryReading.request,
    refresh,
    setError,
    sameMaterialPage,
  );
  const citedDocument = useResearchRead(
    operations,
    readMaterial,
    citedReading?.request,
    refresh,
    setError,
    sameMaterialPage,
  );
  const claim = useResearchRead(
    operations,
    readClaim,
    opened,
    refresh,
    setError,
    sameRevision,
  );
  const document = citedReading ? citedDocument : libraryDocument;
  function setMaterial(request?: MaterialRequest) {
    setCitedReading(undefined);
    setLibraryReading((current) => ({ ...current, request }));
  }
  const citedLine = useRef<HTMLLIElement>(null);
  const claimDetails = useRef<HTMLElement>(null);
  const located = useRef<ResearchArrival>(null);
  useEffect(() => {
    if (located.current === arrival || context.signal.aborted) return;
    const entry =
      target.claim &&
      sameRevision({ id: target.claim, revision: target.revision }, claim)
        ? claimDetails.current
        : target.material && target.firstLine
          ? citedLine.current
          : null;
    if (!entry) return;
    located.current = arrival;
    const active = entry.ownerDocument.activeElement;
    // The Host can hand focus to the enclosing view on open, or restore an
    // evidence button inside the claim on return. Keep that more specific stop.
    if (
      !(active instanceof HTMLElement) ||
      entry.contains(active) ||
      (active !== arrival.openingFocus && !active.contains(entry))
    )
      return;
    if (handoffFocus(active, entry)) {
      entry.scrollIntoView({
        block: entry === claimDetails.current ? "start" : "nearest",
        inline: "nearest",
      });
    }
  }, [arrival, claim, citedDocument, context.signal, target]);

  useEffect(() => {
    const subscription = new AbortController();
    const signal = AbortSignal.any([context.signal, subscription.signal]);
    void context
      .track(() =>
        watchRuntimeTopics(
          context.runtime,
          { topics: ["plugins.dataChanged", "projects.changed"] },
          signal,
          () => {
            setSources([]);
            setLoadedClaims(undefined);
            setRefresh((current) => current + 1);
          },
        ),
      )
      .catch((failure) => {
        if (!signal.aborted) setError(failureText(failure));
      });
    return () => subscription.abort();
  }, [context]);
  useEffect(() => {
    if (
      editing &&
      results.some(
        (claim) => claim.id === editing.id && claim.state === "unavailable",
      )
    ) {
      setEditing(undefined);
      setStatement("");
      setReason("");
      setCitations([]);
    }
  }, [editing, results]);

  useEffect(() => {
    const reader = new AbortController();
    void Promise.all([
      operations.query(library, scope, reader.signal),
      operations.query(claims, scope, reader.signal),
    ]).then(
      ([nextSources, nextResults]) => {
        if (reader.signal.aborted) return;
        setSources(nextSources);
        setLoadedClaims(nextResults);
      },
      (failure) => {
        if (!reader.signal.aborted) setError(failureText(failure));
      },
    );
    return () => reader.abort();
  }, [operations, scope, refresh]);

  async function settle<T>(
    pending: MutationPromise<T>,
    onSuccess: (reply: T) => void,
  ) {
    setBusy(true);
    setRetry(undefined);
    setError(undefined);
    try {
      onSuccess(await pending);
      setRefresh((current) => current + 1);
    } catch (failure) {
      setError(failureText(failure));
      if (mutationSettlementIsUnknown(failure))
        setRetry(() => () => {
          void settle(pending.retry(), onSuccess);
        });
    } finally {
      setBusy(false);
    }
  }
  const addFile = async (replace: boolean) => {
    if (!file || busy || retry) return;
    setBusy(true);
    setError(undefined);
    try {
      if (file.size > 4 * maxMaterialCodePoints)
        throw new Error(t("tooLarge", { limit: maxMaterialCodePoints }));
      const text = new TextDecoder("utf-8", {
        fatal: true,
        ignoreBOM: true,
      }).decode(await file.arrayBuffer());
      const previous =
        replace && document?.document.project === project.id
          ? document.document
          : undefined;
      if (replace && !previous) return;
      await settle(
        operations.command(importMaterial, {
          content: {
            ...scope,
            id: previous?.id ?? crypto.randomUUID(),
            title: title.trim() || previous?.title || file.name,
            source: file.name,
            text,
          },
          expectedRevision: previous?.revision ?? 0,
        }),
        (header) => {
          setFile(undefined);
          if (fileControl.current) fileControl.current.value = "";
          setTitle("");
          setMaterial({
            ...scope,
            id: header.id,
            revision: header.revision,
            page: 1,
          });
        },
      );
    } catch (failure) {
      setError(failureText(failure));
    } finally {
      setBusy(false);
    }
  };
  const mutable = busy || !!retry || project.archived === true;
  const canCite = !mutable && citations.length < 8;
  const addCitation = (citation: Citation) =>
    setCitations((existing) => [...existing, citation]);
  const projectDocument =
    document?.document.project === project.id ? document.document : undefined;
  const exactLink = (value: ResearchTarget) =>
    context.views?.href(context.component.componentId, researchTarget(value));

  return (
    <>
      {error && <p role="alert">{error}</p>}
      <ResearchInbox
        context={context}
        project={project.id}
        claims={results}
        materials={sources}
        t={t}
      />
      <PanelSection title={project.name}>
        <FormActions label={t("title")}>
          <Button
            disabled={busy}
            onClick={() => setRefresh((current) => current + 1)}
            variant="ghost"
          >
            {t("refresh")}
          </Button>
          {retry && (
            <Button disabled={busy} onClick={retry} variant="ghost">
              {t("recover")}
            </Button>
          )}
        </FormActions>
      </PanelSection>
      <PanelSection title={t("materials")}>
        <RecordGroup variant="list" hidden={!sources.length}>
          {sources.map((source) => (
            <RecordButton
              key={source.id}
              aria-current={
                sameRevision(source, document?.document) ? "true" : undefined
              }
              onClick={() => {
                setError(undefined);
                setMaterial({ ...scope, id: source.id, page: 1 });
              }}
            >
              <RecordSummary
                title={source.title}
                description={
                  source.source !== source.title ? source.source : undefined
                }
              />
            </RecordButton>
          ))}
        </RecordGroup>
        <FormField label={t("file")}>
          <input
            ref={fileControl}
            type="file"
            accept=".txt,.md,text/plain,text/markdown"
            disabled={mutable}
            onChange={(event) => setFile(event.target.files?.[0])}
          />
        </FormField>
        <FormField label={t("materialTitle")}>
          <Input
            value={title}
            onChange={(event) => setTitle(event.target.value)}
          />
        </FormField>
        <FormActions label={t("materials")}>
          <Button
            disabled={mutable || !file}
            onClick={() => void addFile(false)}
            variant="ghost"
          >
            {t("import")}
          </Button>
          {projectDocument && !projectDocument.pdf && (
            <Button
              disabled={mutable || !file}
              onClick={() => void addFile(true)}
              variant="ghost"
            >
              {t("replace")}
            </Button>
          )}
        </FormActions>
        <PDFImport
          disabled={mutable}
          replace={!!projectDocument?.pdf}
          t={t}
          onImport={(selection, replace) => {
            void settle(
              operations.command(importPDF, {
                ...scope,
                id:
                  replace && projectDocument
                    ? projectDocument.id
                    : crypto.randomUUID(),
                expectedRevision:
                  replace && projectDocument ? projectDocument.revision : 0,
                ...selection,
              }),
              (header) =>
                setMaterial({
                  ...scope,
                  id: header.id,
                  revision: header.revision,
                  page: 1,
                }),
            );
          }}
        />
        {renderMaterial(libraryReading, libraryDocument, setLibraryReading)}
        {citedReading &&
          renderMaterial(citedReading, citedDocument, setCitedReading, target)}
      </PanelSection>
      <WorkReview
        operations={operations}
        context={context}
        locale={locale}
        translate={t}
        project={project.id}
        claims={loadedClaims}
        refresh={refresh}
        selection={workSelection}
      />
      <PanelSection title={t("claims")}>
        <RecordGroup variant="list" hidden={!results.length}>
          {results.map((item) => (
            <RecordButton
              key={item.id}
              aria-current={sameRevision(item, claim) ? "true" : undefined}
              onClick={() => {
                setError(undefined);
                setOpened({ ...scope, id: item.id });
              }}
            >
              <RecordSummary
                title={item.statement ?? item.id}
                description={t(item.state)}
              />
            </RecordButton>
          ))}
        </RecordGroup>
        {claim && (
          <RecordGroup
            ref={claimDetails}
            tabIndex={-1}
            aria-label={claim.statement ?? claim.id}
          >
            <Metadata>
              {t(claim.state)} · v{String(claim.revision)}
            </Metadata>
            {claim.statement && <RecordBody>{claim.statement}</RecordBody>}
            {claim.reason && <RecordBody>{claim.reason}</RecordBody>}
            {claim.evidence.map((item, index) => {
              const target = researchTarget(citationTarget(project.id, item));
              return (
                <RecordGroup key={index}>
                  <Button
                    onClick={(event) =>
                      context.views?.open(
                        context.component.componentId,
                        target,
                        event.currentTarget,
                      )
                    }
                    variant="ghost"
                  >
                    {item.title} · {item.source} · {String(item.page)}:
                    {String(item.firstLine)}–{String(item.lastLine)}
                    {item.firstColumn !== undefined &&
                      ` · ${item.firstColumn}–${item.lastColumn}`}
                  </Button>
                  <RecordBody>{item.excerpt}</RecordBody>
                  {item.needsRecheck && <Metadata>{t("recheck")}</Metadata>}
                  <CopySourceLink
                    context={context}
                    target={target}
                    label={t("copySourceLink")}
                  />
                </RecordGroup>
              );
            })}
            {context.views && (
              <a
                href={exactLink({
                  ...scope,
                  claim: claim.id,
                  revision: projectNumber(claim.revision),
                })}
              >
                {t("link")}
              </a>
            )}
            {claim.statement &&
              claim.reason &&
              results.some((item) => sameRevision(item, claim)) && (
                <Button
                  disabled={mutable}
                  onClick={() => {
                    setEditing({
                      id: claim.id,
                      revision: projectNumber(claim.revision),
                    });
                    setStatement(claim.statement ?? "");
                    setReason(claim.reason ?? "");
                    setCitations(
                      claim.evidence
                        .filter((item) => !item.needsRecheck)
                        .map(
                          ({
                            documentId,
                            revision,
                            page,
                            firstLine,
                            lastLine,
                            firstColumn,
                            lastColumn,
                          }) => ({
                            documentId,
                            revision,
                            page,
                            firstLine,
                            lastLine,
                            firstColumn,
                            lastColumn,
                          }),
                        ),
                    );
                  }}
                  variant="ghost"
                >
                  {t("revise")}
                </Button>
              )}
          </RecordGroup>
        )}
        <FormField label={t("statement")}>
          <TextArea
            value={statement}
            onChange={(e) => setStatement(e.target.value)}
            {...stylex.props(vocab.autosize)}
          />
        </FormField>
        <FormField label={t("reason")}>
          <TextArea
            value={reason}
            onChange={(e) => setReason(e.target.value)}
            {...stylex.props(vocab.autosize)}
          />
        </FormField>
        <RecordGroup>
          {citations.map((item, index) => (
            <Button
              key={index}
              onClick={() =>
                setCitations((existing) =>
                  existing.filter((_, i) => i !== index),
                )
              }
              variant="ghost"
            >
              {t("remove")} · {item.documentId} · v{String(item.revision)} ·{" "}
              {String(item.page)}:{String(item.firstLine)}–
              {String(item.lastLine)}
              {item.firstColumn !== undefined &&
                ` · ${item.firstColumn}–${item.lastColumn}`}
            </Button>
          ))}
        </RecordGroup>
        <QuoteReview
          context={context}
          operations={operations}
          project={project.id}
          citations={citations}
          refresh={refresh}
          t={t}
          onUse={(basis) =>
            setReason((draft) => (draft ? `${draft}\n\n${basis}` : basis))
          }
        />
        <FormActions label={t("claims")}>
          <Button
            disabled={
              mutable ||
              !statement.trim() ||
              !reason.trim() ||
              !citations.length
            }
            onClick={() => {
              void settle(
                operations.command(accept, {
                  ...scope,
                  id: editing?.id ?? crypto.randomUUID(),
                  expectedRevision: editing?.revision ?? 0,
                  statement: statement.trim(),
                  reason: reason.trim(),
                  citations,
                }),
                (saved) => {
                  setOpened({
                    ...scope,
                    id: saved.id,
                    revision: saved.revision,
                  });
                  setEditing(undefined);
                  setStatement("");
                  setReason("");
                  setCitations([]);
                },
              );
            }}
            variant="ghost"
          >
            {t("accept")}
          </Button>
        </FormActions>
      </PanelSection>
    </>
  );

  function renderMaterial(
    reading: MaterialReading,
    document: MethodOutputs[typeof readMaterial] | undefined,
    update: (next: MaterialReading) => void,
    target?: ResearchTarget,
  ) {
    if (!reading?.request) return null;
    const { request: material, first, last } = reading;
    const projectDocument =
      document?.document.project === project.id ? document.document : undefined;
    const page =
      document?.page === undefined ? 1 : projectNumber(document.page);
    const lines = document?.text.split("\n") ?? [];
    const start = Number(first),
      end = Number(last);
    const validLines =
      Number.isSafeInteger(start) &&
      Number.isSafeInteger(end) &&
      start >= 1 &&
      end >= start &&
      end <= lines.length &&
      lines.slice(start - 1, end).some((line) => line.trim() !== "");
    // Keep the ordinary page and its forms mounted while inspecting a citation.
    return (
      <RecordGroup
        hidden={!document || (reading === libraryReading && !!citedReading)}
      >
        {document && (
          <>
            <Metadata>
              {document.document.title} ·{" "}
              {t("page", { page, total: projectNumber(document.pages) })}
            </Metadata>
            {projectDocument && !projectDocument.pdf && (
              <MoveMaterial
                key={document.document.id}
                context={context}
                project={project.id}
                t={t}
                disabled={mutable}
                onMove={(targetProject) => {
                  void settle(
                    operations.command(move, {
                      ...scope,
                      id: document.document.id,
                      expectedRevision: document.document.revision,
                      targetProject,
                    }),
                    () => {
                      setCitedReading((current) =>
                        current?.request?.id === document.document.id
                          ? undefined
                          : current,
                      );
                      setLibraryReading((current) =>
                        current.request?.id === document.document.id
                          ? { ...current, request: undefined }
                          : current,
                      );
                      setCitations((existing) =>
                        existing.filter(
                          (item) => item.documentId !== document.document.id,
                        ),
                      );
                    },
                  );
                }}
              />
            )}
          </>
        )}
        {/* The requested page owns its draft even while its read is invalidated. */}
        <PDFPageActions
          key={JSON.stringify([material.id, String(material.page ?? 1)])}
          context={context}
          project={project.id}
          document={document}
          page={page}
          disabled={mutable}
          t={t}
          onSave={(correction, onCommitted) => {
            void settle(
              operations.command(correctPDF, {
                ...scope,
                id: material.id,
                page,
                ...correction,
              }),
              (header) => {
                onCommitted();
                setMaterial({
                  ...scope,
                  id: header.id,
                  revision: header.revision,
                  page,
                });
              },
            );
          }}
          onError={setError}
        />
        {document && (
          <>
            <ol style={{ whiteSpace: "pre-wrap", overflowWrap: "anywhere" }}>
              {lines.map((line, index) => {
                const start = target?.firstLine;
                const selected =
                  target &&
                  start !== undefined &&
                  target.material === document.document.id &&
                  target.revision ===
                    projectNumber(document.document.revision) &&
                  (target.page ?? 1) === page &&
                  index + 1 >= start &&
                  index + 1 <= (target.lastLine ?? start);
                return (
                  <li
                    key={index}
                    ref={
                      selected && index + 1 === start ? citedLine : undefined
                    }
                    tabIndex={selected && index + 1 === start ? -1 : undefined}
                  >
                    {selected ? (
                      <CitedLine
                        line={line}
                        firstColumn={target.firstColumn}
                        lastColumn={target.lastColumn}
                      />
                    ) : (
                      line
                    )}
                  </li>
                );
              })}
            </ol>
            <FormActions label={t("materials")}>
              {[-1, 1].map((delta) => (
                <Button
                  key={delta}
                  disabled={
                    page + delta < 1 ||
                    page + delta > projectNumber(document.pages)
                  }
                  onClick={() =>
                    update({
                      ...reading,
                      request: {
                        ...scope,
                        id: document.document.id,
                        revision: document.document.revision,
                        page: page + delta,
                      },
                    })
                  }
                  variant="ghost"
                >
                  {t(delta === -1 ? "previous" : "next")}
                </Button>
              ))}
            </FormActions>
            <FormField label={t("first")}>
              <Input
                inputMode="numeric"
                value={first}
                onChange={(e) => update({ ...reading, first: e.target.value })}
              />
            </FormField>
            <FormField label={t("last")}>
              <Input
                inputMode="numeric"
                value={last}
                onChange={(e) => update({ ...reading, last: e.target.value })}
              />
            </FormField>
            <Button
              disabled={!validLines || !canCite}
              onClick={() =>
                addCitation({
                  documentId: document.document.id,
                  revision: document.document.revision,
                  page,
                  firstLine: start,
                  lastLine: end,
                })
              }
              variant="ghost"
            >
              {t("cite")}
            </Button>
          </>
        )}
        <MaterialTable
          key={material.id}
          operations={operations}
          project={project.id}
          material={
            document?.document.id === material.id
              ? document.document
              : undefined
          }
          canCite={canCite}
          onCite={addCitation}
          t={t}
        />
      </RecordGroup>
    );
  }
}

function CitedLine({
  line,
  firstColumn,
  lastColumn,
}: {
  line: string;
  firstColumn?: number;
  lastColumn?: number;
}) {
  if (firstColumn === undefined || lastColumn === undefined)
    return <mark>{line}</mark>;
  const columns = Array.from(line);
  return (
    <>
      {columns.slice(0, firstColumn - 1).join("")}
      <mark>{columns.slice(firstColumn - 1, lastColumn).join("")}</mark>
      {columns.slice(lastColumn).join("")}
    </>
  );
}

function MoveMaterial({
  context,
  project,
  disabled,
  onMove,
  t,
}: {
  context: ComponentContext;
  project: string;
  disabled: boolean;
  onMove(target: string): void;
  t: Messages;
}) {
  const [projects, setProjects] = useState<Project[]>([]);
  const [selection, setSelection] = useState<string>();
  const [error, setError] = useState<string>();
  useEffect(() => {
    const reader = new AbortController();
    void context
      .track(() =>
        context.runtime.projects
          .list(undefined, AbortSignal.any([context.signal, reader.signal]))
          .autoPagingToArray(),
      )
      .then(
        (values) => {
          if (!reader.signal.aborted)
            setProjects(values.filter((value) => value.id !== project));
        },
        (failure) => {
          if (!reader.signal.aborted) setError(failureText(failure));
        },
      );
    return () => reader.abort();
  }, [context.runtime, context.signal, context.track, project]);
  if (error) return <p role="alert">{error}</p>;
  if (projects.length === 0) return null;
  return (
    <FormActions label={t("move")}>
      <Select
        placeholder={t("targetProject")}
        value={selection ?? null}
        onValueChange={(value) => value !== null && setSelection(value)}
        disabled={disabled}
        items={projects.map((value) => ({
          value: value.id,
          label: value.name,
        }))}
      >
        <Select.Trigger aria-label={t("targetProject")}>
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
      <Button
        disabled={disabled || !selection}
        onClick={() => {
          if (selection) onMove(selection);
        }}
        variant="ghost"
      >
        {t("move")}
      </Button>
    </FormActions>
  );
}
