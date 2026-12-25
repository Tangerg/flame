import {
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  useSyncExternalStore,
} from "react";
import {
  type WorkbenchContext,
  type PluginComponentProps,
  failureText,
  useTranslator,
} from "@flame/component-sdk";
import {
  Button,
  Callout,
  Checkbox,
  Disclosure,
  Metadata,
  Panel,
  PanelHeader,
  PanelSection,
  Toolbar,
  SkeletonText,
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
import { RevisionActivity } from "./activity";
import { Inspector } from "./inspector";
import { EvidencePanel } from "./evidence";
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
  const feedback = useRef<HTMLElement>(null);
  const selection = state.selection;
  const archiveOpen = state.archiveOpen;
  const readingId = selection?.id;
  const previousDocument = useRef<string | undefined>(undefined);
  const previousArchive = useRef(archiveOpen);
  const openForReading: OpenForReading = (value, origin) => {
    if (state.signal.aborted) return;
    state.open(value);
    if (selection && origin.ownerDocument.activeElement === origin) {
      readerEntry.current?.focus({ preventScroll: true });
      readerEntry.current?.scrollIntoView({
        block: "start",
        inline: "nearest",
      });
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
    if (
      !viewport ||
      (readingId === previousDocument.current &&
        archiveOpen === previousArchive.current)
    )
      return;
    previousDocument.current = readingId;
    previousArchive.current = archiveOpen;
    if (!archiveOpen) {
      viewport.scrollTop = 0;
      if (archiveOrigin.current)
        readerEntry.current?.focus({ preventScroll: true });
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
  }, [archiveOpen, readingId]);
  const catalog = useMemo(
    () => readCatalog(state.catalog?.value),
    [state.catalog?.value],
  );
  const document = state.read?.value;
  const studioDocument = useStudioDocument(state);
  const focus =
    state.selection?.id === studioDocument?.document.id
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
    (archiveOpen ? state.list?.loading : state.read?.loading) ||
    state.catalog?.loading;
  const catalogError = state.catalog?.error ?? catalog?.error;
  const renderTarget = selection?.render;
  const preview = document && (
    <EvidencePanel
      key={JSON.stringify([
        document.revision.id,
        renderTarget?.id,
        renderTarget?.page,
      ])}
      state={state}
      document={document}
      target={renderTarget}
      t={t}
    />
  );
  const previewFirst =
    renderTarget !== undefined || document?.revision.format === "pdf";
  const historical =
    document && document.revision.id !== document.document.head;
  return (
    <Panel
      bodyViewportRef={bodyViewport}
      label={t("panel.title")}
      header={<PanelHeader title={t("panel.title")} />}
      controls={
        <Toolbar label={t("panel.controls")}>
          {!archiveOpen && (
            <Button onClick={state.showArchive} variant="ghost">
              {t("list.back")}
            </Button>
          )}
          {(archiveOpen || selection) && (
            <Button
              aria-busy={refreshing || undefined}
              onClick={() => {
                void state.refresh();
              }}
              variant="ghost"
              isPending={refreshing}
            >
              {t("common.refresh")}
            </Button>
          )}
        </Toolbar>
      }
    >
      <Notices
        state={state}
        feedback={feedback}
        onOpen={openForReading}
        locale={locale}
        t={t}
      />
      {state.link && state.link.status !== "opening" && (
        <Callout kind="warning">
          {t("link.unavailable")}{" "}
          {state.link.status === "failed"
            ? failureText(state.link.error, t)
            : state.link.target}
        </Callout>
      )}
      <PendingCommands state={state} feedback={feedback} t={t} />
      <div
        hidden={!archiveOpen}
        style={archiveOpen ? { display: "contents" } : undefined}
      >
        {catalogError !== undefined && (
          <Callout kind="warning">{failureText(catalogError, t)}</Callout>
        )}
        <Disclosure>
          <Disclosure.Heading>
            <Disclosure.Trigger>
              {t("author.new")}
              <Disclosure.Indicator />
            </Disclosure.Trigger>
          </Disclosure.Heading>
          <Disclosure.Content keepMounted>
            <Disclosure.Body>
              <CreateForm state={state} catalog={catalog?.formats} t={t} />
            </Disclosure.Body>
          </Disclosure.Content>
        </Disclosure>
        <Disclosure>
          <Disclosure.Heading>
            <Disclosure.Trigger>
              {t("import.open")}
              <Disclosure.Indicator />
            </Disclosure.Trigger>
          </Disclosure.Heading>
          <Disclosure.Content keepMounted>
            <Disclosure.Body>
              <ImportForm state={state} locale={locale} t={t} />
            </Disclosure.Body>
          </Disclosure.Content>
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
      {!archiveOpen && (
        <PanelSection
          ref={readerEntry}
          tabIndex={-1}
          title={
            document ? <bdi>{document.document.title}</bdi> : t("panel.title")
          }
          description={
            document &&
            (historical
              ? `${t(`format.${document.revision.format}`)} · ${t("revision.historical")}`
              : t(`format.${document.revision.format}`))
          }
          actions={
            document && (
              <>
                {historical && (
                  <Button
                    onClick={({ currentTarget }) =>
                      openForReading(
                        {
                          id: document.document.id,
                          revision: document.document.head,
                        },
                        currentTarget,
                      )
                    }
                    variant="ghost"
                    size="sm"
                  >
                    {t("revision.openHead")}
                  </Button>
                )}
                <ViewedRevision
                  key={document.revision.id}
                  state={state}
                  document={document}
                  t={t}
                />
              </>
            )
          }
        />
      )}
      {state.link?.status === "opening" && (
        <SkeletonText label={t("common.loading")} />
      )}
      <ArchiveReadStatus
        read={studioDocument === document ? state.read : undefined}
        t={t}
      />
      {previewFirst && preview}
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
      {selection && (
        <Disclosure>
          <Disclosure.Heading>
            <Disclosure.Trigger>
              {t("history.title")}
              <Disclosure.Indicator />
            </Disclosure.Trigger>
          </Disclosure.Heading>
          <Disclosure.Content>
            <Disclosure.Body>
              <RevisionHistory
                state={state}
                dateTime={dateTime}
                t={t}
                inspection={inspection.value}
              />
            </Disclosure.Body>
          </Disclosure.Content>
        </Disclosure>
      )}
      {document && (
        <RevisionActivity
          state={state}
          document={document}
          dateTime={dateTime}
          t={t}
        />
      )}
      {document && (
        <Inspector
          key={document.revision.id}
          state={state}
          document={document}
          inspection={inspection}
          catalog={catalog?.formats}
          catalogError={catalogError}
          dateTime={dateTime}
          preview={previewFirst ? undefined : preview}
          locale={locale}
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
  const [error, setError] = useState<unknown>();
  if (viewed === undefined) return null;
  return (
    <>
      <Checkbox
        checked={viewed}
        onCheckedChange={(checked) => {
          if (state.signal.aborted) return;
          try {
            setViewed(checked);
            setError(undefined);
          } catch (failure) {
            setError(failure);
          }
        }}
      >
        {t("viewed.done")}
      </Checkbox>
      {error !== undefined && (
        <Callout kind="warning">
          {t("viewed.failed")} {failureText(error, t)}
        </Callout>
      )}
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
  return state.read?.error === undefined &&
    last?.document.id === state.selection?.id
    ? last
    : undefined;
}

function useDocumentDraft<Format extends DraftFormat>(
  context: WorkbenchContext,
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
