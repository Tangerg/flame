import * as stylex from "@stylexjs/stylex";
import { type ReactNode } from "react";
import {
  CommandActivity,
  defineComponent,
  type PluginComponentProps,
} from "@flame/component-sdk";
import {
  Button,
  Panel,
  PanelHeader,
  PanelFooter,
  FormActions,
  FormField,
  RecordForm,
  RecordTitle,
  TextArea,
  Metadata,
  RecordGroup,
  Toolbar,
  caretToEnd,
  isImeKey,
  vocab,
} from "@flame/ui";
import { type CommandPresentation, type Edit, type Scope } from "./types";
import { MemoryControls } from "./MemoryControls";
import { MemoryDeleteConfirmation } from "./MemoryDeleteConfirmation";
import { MemoryReport } from "./MemoryReport";
import { MemoryFeedback } from "./MemoryFeedback";
import { useMemory } from "./useMemory";
import { useMemoryFilters } from "./useMemoryFilters";
// Installed component bundles use host UI styles without StyleX compilation.
const EDITOR_STYLE = { maxHeight: "40dvh" };
type MemoryState = ReturnType<typeof useMemory>;

// The project scope keys on a Project or the Session's folder; with neither it reads nothing.
function projectScopeUnresolved(
  scope: Scope,
  project: unknown,
  cwd: string | undefined,
): boolean {
  return scope === "project" && !project && !cwd;
}

function MemoryEditPane({
  memory,
  edit,
  feedback,
  check,
}: {
  memory: MemoryState;
  edit: NonNullable<MemoryState["edit"]>;
  feedback: ReactNode;
  check?: () => void;
}) {
  if (edit.type !== "delete")
    return (
      <MemoryEditor {...memory} edit={edit} feedback={feedback} check={check} />
    );
  return (
    <MemoryDeleteConfirmation
      item={edit.item}
      feedback={feedback}
      pending={memory.pending}
      locked={memory.locked}
      check={check}
      cancel={() => memory.closeEditor()}
      confirm={memory.deleteEdited}
      resolveOpener={memory.resolveOpener}
      resultFocus={memory.recordResult}
      t={memory.t}
    />
  );
}

export const Memory = defineComponent((source) => {
  const activity = new CommandActivity<CommandPresentation>(source.signal);
  return (props) => <MemoryPanel {...props} activity={activity} />;
});

function MemoryPanel({
  context,
  locale,
  activity,
}: PluginComponentProps & { activity: CommandActivity<CommandPresentation> }) {
  const filters = useMemoryFilters();
  const memory = useMemory(context, locale, filters, activity);
  const {
    t,
    edit,
    locked,
    closeEditor,
    scope,
    cwd,
    project,
    read,
    pending,
    showPage,
    editItem,
    removeItem,
    editorFeedback,
    editorRecovery,
    recordRecovery,
    reconcile,
    change,
    current,
    summary,
    recordFeedback,
    recordResult,
    canRestoreFocus,
  } = memory;
  // Outside a Project, Memory's project scope keys on the Session's folder.
  const scopeLabel = (value: Scope) =>
    value === "project" && !context.project ? "folder" : value;
  const editFeedback = (editorFeedback || editorRecovery) && (
    <MemoryFeedback
      canRestoreFocus={canRestoreFocus}
      feedback={editorFeedback}
      original={editorRecovery?.idempotencyKey}
      pending={pending}
      scopeLabel={scopeLabel}
      t={t}
    />
  );
  return (
    <Panel
      label={t("panel.title")}
      onKeyDown={(event) => {
        if (
          event.key !== "Escape" ||
          event.defaultPrevented ||
          isImeKey(event.nativeEvent) ||
          !edit
        )
          return;
        // This non-modal task keeps independent catalog actions available.
        event.preventDefault();
        event.stopPropagation();
        if (!locked) closeEditor();
      }}
      header={
        <PanelHeader
          size="md"
          title={t("panel.title")}
          context={
            projectScopeUnresolved(scope, project, cwd) && (
              <Metadata>{t("scope.none")}</Metadata>
            )
          }
        />
      }
      controls={
        <MemoryControls
          {...memory}
          filters={filters}
          scopeLabel={scopeLabel}
          noTarget={!project && cwd === undefined}
        />
      }
    >
      {read.loading && !current && (
        <Metadata role="status">{t("reading")}</Metadata>
      )}
      {read.error && <p role="alert">{read.error}</p>}
      {memory.observationError && <p role="alert">{memory.observationError}</p>}
      {edit && (
        <MemoryEditPane
          memory={memory}
          edit={edit}
          feedback={editFeedback}
          check={
            editorRecovery && (() => reconcile(editorRecovery.idempotencyKey))
          }
        />
      )}
      {(current || recordFeedback || recordRecovery) && (
        <>
          <MemoryReport
            t={t}
            locale={locale}
            canRestoreFocus={canRestoreFocus}
            page={current?.page}
            pageNumber={current?.cursors.length ?? 1}
            summary={summary}
            filters={filters}
            feedback={
              <MemoryFeedback
                canRestoreFocus={canRestoreFocus}
                feedback={recordFeedback}
                original={recordRecovery?.idempotencyKey}
                pending={pending}
                reconcile={
                  recordRecovery &&
                  (() => reconcile(recordRecovery.idempotencyKey))
                }
                result={recordResult}
                scopeLabel={scopeLabel}
                t={t}
              />
            }
            resultFocus={recordResult}
            authoring={Boolean(edit)}
            disabled={locked || read.loading || Boolean(read.error)}
            edit={editItem}
            remove={removeItem}
            context={context}
            command={(method, input, intent) =>
              change(method, input, intent, "record")
            }
          />
          {current && (
            <MemoryPager
              t={t}
              cursors={current.cursors}
              nextCursor={current.page.nextCursor}
              loading={read.loading}
              pending={pending}
              onPage={showPage}
            />
          )}
        </>
      )}
    </Panel>
  );
}

function MemoryPager({
  t,
  cursors,
  nextCursor,
  loading,
  pending,
  onPage,
}: {
  t: MemoryState["t"];
  cursors: string[];
  nextCursor: string;
  loading: boolean;
  pending: boolean;
  onPage(cursors: string[], control: HTMLElement): void;
}) {
  if (cursors.length <= 1 && !nextCursor) return null;
  return (
    <PanelFooter>
      <Toolbar label={t("pages.label")}>
        <Button
          focusableWhenDisabled
          disabled={loading || pending || cursors.length === 1}
          onClick={(event) => onPage(cursors.slice(0, -1), event.currentTarget)}
          variant="ghost"
        >
          {t("common.previousPage")}
        </Button>
        <Button
          focusableWhenDisabled
          disabled={loading || pending || !nextCursor}
          onClick={(event) =>
            onPage([...cursors, nextCursor], event.currentTarget)
          }
          variant="ghost"
        >
          {t("common.nextPage")}
        </Button>
      </Toolbar>
    </PanelFooter>
  );
}

function MemoryEditor({
  t,
  edit,
  feedback,
  check,
  locked,
  pending,
  editorElement,
  setEdit,
  closeEditor,
  saveEdit,
}: Pick<
  MemoryState,
  | "t"
  | "locked"
  | "pending"
  | "editorElement"
  | "setEdit"
  | "closeEditor"
  | "saveEdit"
> & {
  edit: Exclude<Edit, { type: "delete" }>;
  feedback: ReactNode;
  check?: () => void;
}) {
  const title = edit.type === "add" ? t("add") : t("edit");
  const unchanged =
    edit.type === "update" && edit.content.trim() === edit.item.content;
  return (
    <RecordForm ref={editorElement} aria-label={title} data-focus-unit="">
      <RecordGroup>
        <RecordTitle>{title}</RecordTitle>
        <FormField>
          <TextArea
            ref={caretToEnd}
            aria-label={t("content.label")}
            autoFocus
            rows={2}
            style={EDITOR_STYLE}
            value={edit.content}
            onChange={(event) =>
              setEdit({ ...edit, content: event.target.value })
            }
            readOnly={locked}
            aria-disabled={locked || undefined}
            {...stylex.props(vocab.autosize)}
          />
        </FormField>
      </RecordGroup>
      <FormActions label={t("save.actions.label")} feedback={feedback}>
        <Button
          disabled={locked}
          focusableWhenDisabled
          variant="ghost"
          onClick={() => closeEditor()}
        >
          {t("common.cancel")}
        </Button>
        <Button
          disabled={
            check ? pending : locked || !edit.content.trim() || unchanged
          }
          onClick={check ?? saveEdit}
          variant="primary"
          isPending={pending}
        >
          {check ? t("feedback.check") : t("common.save")}
        </Button>
      </FormActions>
    </RecordForm>
  );
}
