import {
  Copy,
  Download,
  History,
  Link,
  Plus,
  Trash,
  Upload,
} from "@flame/icons/react";
import { useMemo, useRef, useState } from "react";
import {
  KeptStateNotice,
  type PluginComponentProps,
  failureText,
  lifetimeKey,
  useTranslator,
} from "@flame/component-sdk";
import {
  Button,
  CopyMenu,
  Notice,
  Checkbox,
  Disclosure,
  RecordActions,
  RecordMeta,
  RecordPanel,
  PanelHeader,
  PanelTitle,
  DialogPresence,
  Icon,
  handoffFocus,
  MoreMenu,
  SkeletonText,
  Spinner,
  useFocusReturn,
  useNow,
} from "@flame/ui";
import { DocumentDialog } from "./documentDialog";
import { ExportDialog } from "./exportDialog";
import { CreateForm } from "./authoring";
import {
  ArchiveControls,
  ArchiveList,
  RevisionHistory,
  DocumentReadStatus,
  revisionLabel,
  useArchiveFilters,
  type OpenForReading,
} from "./archive";
import { ImportForm } from "./importing";
import { SlideStudio } from "./slides";
import { DocumentStudio } from "./docs";
import { linksTo } from "./live";
import { WorkbookStudio } from "./sheets";
import { useDeliverables, type DeliverablesState } from "./useDeliverables";
import type { DocumentRead } from "./types";
import { catalogs } from "./catalogs";
import { inspectRevision } from "./capabilities";
import { Notices, PendingCommands } from "./notices";
import { RevisionActivity } from "./activity";
import { Comments } from "./comments";
import { Inspector } from "./inspector";
import {
  EvidencePanel,
  ResearchReference,
  useRenderSelection,
} from "./evidence";
import { useDocumentDraft } from "./draft-storage";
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
  const state = useDeliverables(context, locale);
  const filters = useArchiveFilters(locale);
  const [origin, setOrigin] = useState<HTMLElement>();
  const { openedFrom, finalFocus } = useFocusReturn();
  const [dialog, setDialog] = useState<
    | { action: "new" | "import" }
    | { action: "export"; revision: string }
    | { action: "copy" | "remove" | "restore"; revision: string }
  >();
  const menu = useRef<HTMLButtonElement>(null);
  const exportButton = useRef<HTMLButtonElement>(null);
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
  const { catalogError } = state;
  const document = state.shown;
  const [sheet, setSheet] = useState<{ documentId: string; id: string }>();
  if (sheet && sheet.documentId !== document?.document.id) setSheet(undefined);
  const switching = document && document.revision.id !== selection?.revision;
  // A dialog is about the version asked for and opens once that one is shown.
  if (
    dialog &&
    "revision" in dialog &&
    (dialog.revision !== selection?.revision ||
      (dialog.action === "remove" &&
        !switching &&
        dialog.revision !== document?.document.head))
  ) {
    setDialog(undefined);
  }
  function ask(action: "export" | "copy" | "remove" | "restore") {
    if (selection) setDialog({ action, revision: selection.revision });
  }
  const focus = switching ? undefined : selection;
  const { installationId } = context.component;
  const drafts = {
    docx: useDocumentDraft(installationId, "docx", document),
    xlsx: useDocumentDraft(installationId, "xlsx", document),
    pptx: useDocumentDraft(installationId, "pptx", document),
  };
  const local =
    document && document.revision.format !== "pdf"
      ? drafts[document.revision.format]
      : undefined;
  const draftIssues = [local?.issue, state.comments.issue, state.reviews.issue];
  // Dialogs and the draft's own bar show the progress of their commands, and
  // what a command has just made arrives as its outcome.
  const working =
    !dialog &&
    !local?.editor.draft?.operations.length &&
    state.commands.some((command) => command.state === "active");
  const made =
    state.notice?.kind === "command" &&
    state.notice.revision?.id === selection?.revision;
  const busy = working
    ? t("command.running")
    : switching && !made
      ? t("common.loading")
      : undefined;
  const inspection = useMemo(
    () => inspectRevision(document),
    [document?.inspectionJSON, document?.revision.format],
  );
  const renderTarget = focus?.render;
  const view = useRenderSelection(document, renderTarget);
  const preview = document && (
    <EvidencePanel
      key={view.key}
      state={state}
      document={document}
      view={view}
      dateTime={dateTime}
      t={t}
    />
  );
  const previewFirst =
    renderTarget !== undefined || document?.revision.format === "pdf";
  const historical =
    document && document.revision.id !== document.document.head;
  const today = useNow("day");
  const version = document
    ? revisionLabel(
        state.history?.value?.known.get(document.revision.id) ??
          document.revision,
        locale,
        today,
        t,
      )
    : "";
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
          {busy && <Spinner isDelayed aria-label={busy} />}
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
          <Button
            ref={exportButton}
            size="sm"
            variant="ghost"
            disabled={!!state.transfer}
            focusableWhenDisabled
            onClick={() => ask("export")}
          >
            <Icon glyph={Download} />
            {t("export.action")}
          </Button>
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
              onAfterClose={() => ask("copy")}
            />
            {linksTo(
              state,
              {
                live: {
                  documentId: document.document.id,
                  viewed: document.revision.id,
                  head: document.document.head,
                },
              },
              t,
            ).map((link) => (
              <CopyMenu.Item key={link.label} icon={Link} {...link} />
            ))}
            {historical ? (
              <MoreMenu.Item
                icon={History}
                label={t("history.restore")}
                disabled={state.blocked}
                onAfterClose={() => ask("restore")}
              />
            ) : (
              <MoreMenu.Item
                icon={Trash}
                label={t("remove.action")}
                disabled={state.blocked}
                variant="danger"
                onAfterClose={() => ask("remove")}
              />
            )}
          </MoreMenu>
        </RecordActions>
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
      <DocumentReadStatus
        read={switching ? undefined : state.read}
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
      {document?.revision.format === "pptx" && (
        <SlideStudio
          key={document.document.id}
          state={state}
          document={document}
          {...drafts.pptx.editor}
          link={focus}
          dateTime={dateTime}
          t={t}
        />
      )}
      {document?.revision.format === "docx" && (
        <DocumentStudio
          key={document.document.id}
          state={state}
          document={document}
          {...drafts.docx.editor}
          link={focus}
          dateTime={dateTime}
          t={t}
        />
      )}
      {document?.revision.format === "xlsx" && (
        <WorkbookStudio
          key={document.document.id}
          state={state}
          document={document}
          sheetId={sheet?.id}
          setSheetId={(id) =>
            setSheet({ documentId: document.document.id, id })
          }
          {...drafts.xlsx.editor}
          link={focus}
          dateTime={dateTime}
          t={t}
        />
      )}
      {selection && (
        <Disclosure summary={t("history.title")}>
          <RevisionHistory
            state={state}
            onOpen={(value, trigger) => {
              handoffFocus(trigger, body.current);
              state.open(value);
            }}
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
          dateTime={dateTime}
          preview={previewFirst ? undefined : preview}
          t={t}
        />
      )}
    </>
  );
  return (
    <RecordPanel
      label={title}
      listPending={state.list?.loading ?? true}
      view={filters.view}
      bodyViewportRef={body}
      header={<PanelHeader title={title} />}
      controls={
        <ArchiveControls
          filters={filters}
          actions={
            <>
              <Button
                variant="tertiary"
                onClick={(event) =>
                  startDocument("import", event.currentTarget)
                }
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
      }
      feedback={
        <>
          <Notices state={state} covered={!!dialog} t={t} />
          <PendingCommands state={state} body={body} t={t} />
          <KeptStateNotice
            title={
              state.choices.issue && !draftIssues.some(Boolean)
                ? t("suggestions.history")
                : undefined
            }
            issues={[...draftIssues, state.choices.issue]}
            t={t}
          />
        </>
      }
      opened={
        state.archiveOpen
          ? undefined
          : {
              id: selection?.id ?? "link",
              view: document?.revision.id ?? selection?.revision,
              row: origin,
              title: name,
              heading: historical && (
                <PanelTitle size="sm" aria-level={2}>
                  {name}{" "}
                  <RecordMeta>
                    {t("revision.historical")}
                    <time dateTime={document.revision.createdAt}>
                      {version}
                    </time>
                  </RecordMeta>
                </PanelTitle>
              ),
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
        filters={filters}
        draftLabel={(entry) => {
          if (!state.archiveOpen) return;
          const saved =
            entry.format === "pdf"
              ? undefined
              : drafts[entry.format].store.get(entry.id);
          const annotations = [state.comments, state.reviews];
          if (
            (saved?.issue && saved.issue.kind !== "read" && saved.value) ||
            annotations.some(({ temporary }) => temporary.has(entry.id))
          ) {
            return t("draft.temporary");
          }
          if (
            saved?.issue?.kind === "clear" ||
            annotations.some(({ uncleared }) => uncleared.has(entry.id))
          ) {
            return t("draft.notCleared");
          }
          if (
            saved?.value?.operations.length ||
            annotations.some(({ hasDraft }) => hasDraft(entry.id))
          ) {
            return t("draft.title");
          }
        }}
        onOpen={openFromArchive}
        locale={locale}
        t={t}
      />
      <DialogPresence>
        {dialog?.action === "new" && (
          <CreateForm
            state={state}
            finalFocus={finalFocus}
            onClose={closeDialog}
            t={t}
          />
        )}
        {dialog?.action === "import" && (
          <ImportForm
            state={state}
            finalFocus={finalFocus}
            onClose={closeDialog}
            t={t}
          />
        )}
        {dialog?.action === "export" && document && !switching && (
          <ExportDialog
            version={version}
            state={state}
            document={document}
            hasDraft={!!local?.editor.draft?.operations.length}
            inspection={inspection.value}
            sheetId={sheet?.id}
            view={view}
            dateTime={dateTime}
            finalFocus={exportButton}
            onClose={closeDialog}
            t={t}
          />
        )}
        {dialog &&
          "revision" in dialog &&
          dialog.action !== "export" &&
          document &&
          !switching && (
            <DocumentDialog
              action={dialog.action}
              version={version}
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

export function Deliverables({ context, locale }: PluginComponentProps) {
  return (
    <Workspace key={lifetimeKey(context)} context={context} locale={locale} />
  );
}
