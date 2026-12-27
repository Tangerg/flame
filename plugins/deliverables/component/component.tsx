import { Copy, Plus, Trash, Upload } from "@flame/icons/react";
import { useMemo, useRef, useState, useSyncExternalStore } from "react";
import {
  type WorkbenchContext,
  type PluginComponentProps,
  failureText,
  useTranslator,
} from "@flame/component-sdk";
import {
  Button,
  Notice,
  Checkbox,
  Disclosure,
  RecordActions,
  RecordPanel,
  PanelHeader,
  DialogPresence,
  Icon,
  MoreMenu,
  SkeletonText,
  useFocusReturn,
} from "@flame/ui";
import { DocumentDialog } from "./documentDialog";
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
import { Comments } from "./comments";
import { Inspector } from "./inspector";
import { EvidencePanel, ResearchReference } from "./evidence";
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
  const [origin, setOrigin] = useState<HTMLElement>();
  const { openedFrom, finalFocus } = useFocusReturn();
  const [dialog, setDialog] = useState<
    | { action: "new" | "import" }
    | { action: "copy" | "remove"; revision: string }
  >();
  const menu = useRef<HTMLButtonElement>(null);
  if (state.archiveOpen && !dialog && origin) setOrigin(undefined);
  function startDocument(action: "new" | "import", trigger: HTMLElement) {
    openedFrom(trigger);
    setOrigin(trigger);
    setDialog({ action });
  }
  function closeDialog() {
    setDialog((current) => (current === dialog ? undefined : current));
    state.dismissError();
  }
  const body = useRef<HTMLDivElement>(null);
  const selection = state.selection;
  const openFromArchive: OpenForReading = (value, origin) => {
    setOrigin(origin);
    state.open(value);
  };
  const catalog = useMemo(
    () => readCatalog(state.catalog?.value),
    [state.catalog?.value],
  );
  const document = state.read?.value;
  if (
    dialog &&
    "revision" in dialog &&
    (dialog.revision !== document?.revision.id ||
      (dialog.action === "remove" &&
        dialog.revision !== document.document.head))
  )
    setDialog(undefined);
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
      dateTime={dateTime}
      t={t}
    />
  );
  const previewFirst =
    renderTarget !== undefined || document?.revision.format === "pdf";
  const historical =
    document && document.revision.id !== document.document.head;
  const title = t("panel.title");
  const name =
    document?.document.title ??
    state.list?.value?.entries.find((entry) => entry.id === selection?.id)
      ?.title ??
    title;
  const reader = (
    <>
      {document && (
        <RecordActions>
          {historical && (
            <Button
              onClick={() =>
                state.open({
                  id: document.document.id,
                  revision: document.document.head,
                })
              }
              variant="ghost"
              size="sm"
            >
              {t("revision.openHead")}
            </Button>
          )}
          {document.revision.format !== "pdf" && (
            <ResearchReference state={state} document={document} t={t} />
          )}
          <ViewedRevision
            key={document.revision.id}
            state={state}
            document={document}
            t={t}
          />
          <MoreMenu ref={menu} label={t("more")}>
            <MoreMenu.Item
              icon={Copy}
              label={t("copy.action")}
              disabled={state.blocked}
              onAfterClose={() =>
                setDialog({ action: "copy", revision: document.revision.id })
              }
            />
            {!historical && (
              <MoreMenu.Item
                icon={Trash}
                label={t("remove.action")}
                disabled={state.blocked}
                variant="danger"
                onAfterClose={() =>
                  setDialog({
                    action: "remove",
                    revision: document.revision.id,
                  })
                }
              />
            )}
          </MoreMenu>
        </RecordActions>
      )}
      {historical && document.revision.format === "pdf" && (
        <Notice status="default">{t("revision.historical")}</Notice>
      )}
      {state.link && state.link.status !== "opening" && (
        <Notice status="warning" title={t("link.unavailable")}>
          {state.link.status === "failed"
            ? failureText(state.link.error, t)
            : state.link.target}
        </Notice>
      )}
      {state.link?.status === "opening" && (
        <SkeletonText label={t("common.loading")} />
      )}
      <ArchiveReadStatus
        read={studioDocument === document ? state.read : undefined}
        retry={state.refresh}
        t={t}
      />
      {previewFirst && preview}
      {document?.revision.format === "pdf" && (
        <Comments
          key={document.document.id}
          state={state}
          document={document}
          dateTime={dateTime}
          t={t}
        />
      )}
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
        <Disclosure summary={t("history.title")}>
          <RevisionHistory
            state={state}
            dateTime={dateTime}
            t={t}
            inspection={inspection.value}
          />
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
    </>
  );
  return (
    <RecordPanel
      label={title}
      listPending={!state.list?.value && state.list?.error === undefined}
      bodyViewportRef={body}
      header={<PanelHeader title={title} />}
      feedback={
        <>
          {(!dialog || state.notice?.kind !== "error") && (
            <Notices state={state} locale={locale} t={t} />
          )}
          <PendingCommands state={state} body={body} t={t} />
        </>
      }
      opened={
        state.archiveOpen
          ? undefined
          : {
              id: selection?.id ?? "link",
              view: selection?.revision,
              row: origin,
              title: name,
              backLabel: t("list.back"),
              onBack: state.showArchive,
              children: reader,
            }
      }
    >
      {catalogError !== undefined && (
        <Notice
          status="warning"
          action={{ label: t("common.retry"), onClick: state.refresh }}
        >
          {failureText(catalogError, t)}
        </Notice>
      )}
      <ArchiveList
        state={state}
        onOpen={openFromArchive}
        locale={locale}
        actions={
          <>
            <Button
              variant="tertiary"
              onClick={(event) => startDocument("import", event.currentTarget)}
            >
              <Icon glyph={Upload} size="sm" /> {t("import.open")}
            </Button>
            <Button
              variant="primary"
              onClick={(event) => startDocument("new", event.currentTarget)}
            >
              <Icon glyph={Plus} size="sm" /> {t("author.new")}
            </Button>
          </>
        }
        t={t}
      />
      <Capabilities
        catalog={catalog}
        limits={state.catalog?.value?.limitsJSON}
        t={t}
      />
      <DialogPresence>
        {dialog?.action === "new" && (
          <CreateForm
            state={state}
            finalFocus={finalFocus}
            catalog={catalog?.formats}
            onClose={closeDialog}
            t={t}
          />
        )}
        {dialog?.action === "import" && (
          <ImportForm
            state={state}
            finalFocus={finalFocus}
            locale={locale}
            onClose={closeDialog}
            t={t}
          />
        )}
        {dialog && "revision" in dialog && document && (
          <DocumentDialog
            action={dialog.action}
            state={state}
            document={document}
            menu={menu}
            onClose={closeDialog}
            t={t}
          />
        )}
      </DialogPresence>
    </RecordPanel>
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
        <Notice status="warning">
          {t("viewed.failed")} {failureText(error, t)}
        </Notice>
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
