import {
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  useSyncExternalStore,
} from "react";
import {
  type ComponentContext,
  type PluginComponentProps,
  failureText,
  useTranslator,
} from "@flame/component-sdk";
import {
  Button,
  Callout,
  Checkbox,
  Disclosure,
  Panel,
  PanelHeader,
  PanelSection,
  Toolbar,
} from "@flame/ui";
import { CreateForm } from "./authoring";
import {
  ArchiveList,
  RevisionHistory,
  ArchiveReadStatus,
  type OpenForReading,
} from "./archive";
import { ImportForm } from "./importing";
import { SlideStudio } from "./slides";
import { DocumentStudio } from "./docs";
import { WorkbookStudio } from "./sheets";
import { useDeliverables, type DeliverablesState } from "./useDeliverables";
import type { DocumentRead } from "./types";
import { catalogs } from "./catalogs";
import { Capabilities, inspectRevision, readCatalog } from "./capabilities";
import { Notices, PendingCommands } from "./notices";
import { Inspector } from "./inspector";
import { SalesPublication } from "./salesPublication";
import type { DraftFormat, DraftOperation } from "../contracts/content";
import { DraftStore } from "./draft-storage";
import type { DraftUpdate } from "./live-draft";
import { useViewedRevision } from "./viewed-revision";

export { DeliverableResult } from "./tool-result";
export { DeliverableReviews } from "./reviews";

function Workspace({ context, locale }: PluginComponentProps) {
  const t = useTranslator(catalogs, locale);
  const dateTime = useMemo(
    () =>
      new Intl.DateTimeFormat(locale, {
        dateStyle: "medium",
        timeStyle: "medium",
      }),
    [locale],
  );
  const state = useDeliverables(context);
  const bodyViewport = useRef<HTMLDivElement>(null);
  const archiveSearchField = useRef<HTMLInputElement>(null);
  const archiveOrigin = useRef<{
    element: HTMLElement;
    scrollTop: number;
  }>(null);
  const readerEntry = useRef<HTMLElement>(null);
  const selection = state.selection;
  const reading = selection !== undefined;
  const readingId = selection?.id;
  const previousDocument = useRef<string | undefined>(undefined);
  const openForReading: OpenForReading = (value, origin) => {
    if (state.signal.aborted) return;
    state.open(value);
    if (reading && origin.ownerDocument.activeElement === origin) {
      readerEntry.current?.focus({ preventScroll: true });
      readerEntry.current?.scrollIntoView({ block: "start", inline: "nearest" });
    }
  };
  const openFromArchive: OpenForReading = (value, origin) => {
    const viewport = bodyViewport.current;
    if (viewport && !state.signal.aborted) {
      archiveOrigin.current = {
        element: origin,
        scrollTop: viewport.scrollTop,
      };
    }
    openForReading(value, origin);
  };
  useLayoutEffect(() => {
    const viewport = bodyViewport.current;
    if (!viewport || readingId === previousDocument.current) return;
    previousDocument.current = readingId;
    if (readingId) {
      viewport.scrollTop = 0;
      if (archiveOrigin.current) readerEntry.current?.focus({ preventScroll: true });
      return;
    }
    const origin = archiveOrigin.current;
    archiveOrigin.current = null;
    viewport.scrollTop = origin?.scrollTop ?? 0;
    if (origin && viewport.contains(origin.element)) {
      origin.element.focus({ preventScroll: true });
      if (origin.element.ownerDocument.activeElement === origin.element) return;
    }
    archiveSearchField.current?.focus();
  }, [readingId]);
  const catalog = useMemo(
    () => readCatalog(state.catalog?.value),
    [state.catalog?.value],
  );
  const document = state.read?.value;
  const studioDocument = useStudioDocument(state);
  const focus = state.selection?.id === studioDocument?.document.id
    ? state.selection
    : undefined;
  const slideDraft = useDocumentDraft(context, "pptx", studioDocument);
  const sheetDraft = useDocumentDraft(context, "xlsx", studioDocument);
  const docDraft = useDocumentDraft(context, "docx", studioDocument);
  const inspection = useMemo(
    () => inspectRevision(document),
    [document?.inspectionJSON, document?.revision.format],
  );
  const refreshing =
    (reading ? state.read?.loading : state.list?.loading) || state.catalog?.loading;
  const catalogError = state.catalog?.error ?? catalog?.error;
  const renderTarget = selection?.render;
  return (
    <Panel
      bodyViewportRef={bodyViewport}
      label={t("panel.title")}
      header={<PanelHeader title={t("panel.title")} />}
      controls={
        <Toolbar label={t("panel.controls")}>
          {selection && (
            <Button onClick={state.showArchive}>
              {t("list.back")}
            </Button>
          )}
          <Button
            pending={refreshing}
            aria-busy={refreshing || undefined}
            onClick={() => {
              void state.refresh();
            }}
          >
            {t("refresh")}
          </Button>
        </Toolbar>
      }
    >
      <Notices state={state} onOpen={openForReading} t={t} />
      {state.linkError && (
        <Callout kind="warning">
          {t("link.unavailable")} {state.linkError}
        </Callout>
      )}
      <PendingCommands state={state} t={t} />
      {catalogError && <Callout kind="warning">{catalogError}</Callout>}
      <div hidden={reading} style={reading ? undefined : { display: "contents" }}>
        <Disclosure title={t("author.new")} keepMounted>
          <CreateForm state={state} catalog={catalog?.formats} t={t} />
        </Disclosure>
        <Disclosure title={t("import.open")} keepMounted>
          <ImportForm state={state} t={t} />
        </Disclosure>
        <ArchiveList
          state={state}
          dateTime={dateTime}
          onOpen={openFromArchive}
          searchFieldRef={archiveSearchField}
          t={t}
        />
        <Capabilities
          catalog={catalog}
          limits={state.catalog?.value?.limitsJSON}
          t={t}
        />
      </div>
      {reading && (
        <PanelSection
          ref={readerEntry}
          tabIndex={-1}
          title={document ? <bdi>{document.document.title}</bdi> : t("panel.title")}
          description={document && (
            document.revision.id === document.document.head
              ? t(`format.${document.revision.format}`)
              : `${t(`format.${document.revision.format}`)} · ${t("revision.historical")}`
          )}
          actions={document && (
            <ViewedRevision
              key={document.revision.id}
              state={state}
              document={document}
              t={t}
            />
          )}
        />
      )}
      <ArchiveReadStatus
        read={studioDocument === document ? state.read : undefined}
        t={t}
      />
      {studioDocument?.revision.format === "pptx" && (
        <SlideStudio
          key={studioDocument.document.id}
          state={state}
          document={studioDocument}
          {...slideDraft}
          link={focus}
          dateTime={dateTime}
          t={t}
        />
      )}
      {studioDocument?.revision.format === "docx" && (
        <DocumentStudio
          key={studioDocument.document.id}
          state={state}
          document={studioDocument}
          {...docDraft}
          link={focus}
          dateTime={dateTime}
          t={t}
        />
      )}
      {studioDocument?.revision.format === "xlsx" && (
        <WorkbookStudio
          key={studioDocument.document.id}
          state={state}
          document={studioDocument}
          {...sheetDraft}
          link={focus}
          dateTime={dateTime}
          t={t}
        />
      )}
      {reading && (
        <Disclosure title={t("history.title")}>
          <RevisionHistory
            state={state}
            dateTime={dateTime}
            t={t}
            inspection={inspection.value}
          />
        </Disclosure>
      )}
      <SalesPublication state={state} document={document} reading={reading} locale={locale} />
      {document && (
        <Inspector
          key={JSON.stringify([document.revision.id, renderTarget?.id, renderTarget?.page])}
          state={state}
          document={document}
          inspection={inspection}
          catalog={catalog?.formats}
          dateTime={dateTime}
          onOpen={openForReading}
          t={t}
        />
      )}
    </Panel>
  );
}

function ViewedRevision({
  state,
  document,
  t,
}: {
  state: DeliverablesState;
  document: DocumentRead;
  t: ReturnType<typeof useTranslator>;
}) {
  const { viewed, setViewed } = useViewedRevision(
    state.context,
    document.revision.id,
  );
  const [error, setError] = useState<string>();
  if (viewed === undefined) return null;
  return (
    <>
      <Checkbox
        label={t("viewed.done")}
        checked={viewed}
        onCheckedChange={(checked) => {
          if (state.signal.aborted) return;
          try {
            setViewed(checked);
            setError(undefined);
          } catch (failure) {
            setError(failureText(failure));
          }
        }}
      />
      {error && <Callout kind="warning">{t("viewed.failed")} {error}</Callout>}
    </>
  );
}

// An editor keeps the revision it shows while another revision of the same
// document is read, so it stays mounted and keeps its place.
function useStudioDocument(state: DeliverablesState): DocumentRead | undefined {
  const document = state.read?.value;
  const [last, setLast] = useState(document);
  if (document && document !== last) setLast(document);
  if (document) return document;
  return !state.read?.error && last?.document.id === state.selection?.id
    ? last
    : undefined;
}

function useDocumentDraft<Format extends DraftFormat>(
  context: ComponentContext,
  format: Format,
  document: DocumentRead | undefined,
) {
  const [store] = useState(
    () => new DraftStore(context.component.installationId, format),
  );
  const id =
    document?.revision.format === format ? document.document.id : undefined;
  const draft = useSyncExternalStore(store.subscribe, () =>
    id === undefined ? undefined : store.get(id),
  );
  return {
    draft,
    onDraft: (update: DraftUpdate<DraftOperation<Format>>) => {
      if (id !== undefined) store.update(id, update);
    },
  };
}

export function Deliverables({ context, locale }: PluginComponentProps) {
  const instance = useMemo(() => crypto.randomUUID(), [context.signal]);
  return <Workspace key={instance} context={context} locale={locale} />;
}
