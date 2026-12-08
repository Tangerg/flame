import * as stylex from "@stylexjs/stylex";
import { type ReactNode } from "react";
import {
  CommandActivity,
  defineComponent,
  type PluginComponentProps,
} from "@flame/component-sdk";
import { Refresh, Plus } from "@flame/icons/react";
import {
  Button,
  Panel,
  PanelHeader,
  Icon,
  Hang,
  PanelFooter,
  Disclosure,
  FormActions,
  FormField,
  RecordForm,
  RecordTitle,
  TextArea,
  Checkbox,
  Metadata,
  RecordGroup,
  RecordMeta,
  SearchField,
  FilterBar,
  Select,
  Toolbar,
  isImeKey,
  vocab,
  Label,
  ListBox,
  ToggleButtonGroup,
  ToggleButton,
  Tooltip,
} from "@flame/ui";
import { type CommandPresentation, type Edit, type Scope } from "./types";
import { MemoryDeleteConfirmation } from "./MemoryDeleteConfirmation";
import { MemoryReport } from "./MemoryReport";
import { MemoryFeedback } from "./MemoryFeedback";
import { useMemory } from "./useMemory";
import {
  useMemoryFilters,
  type MemoryFilterState,
  ORIGIN_FILTERS,
  STATUS_FILTERS,
} from "./useMemoryFilters";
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

function MemoryReadStatus({
  read,
  t,
}: {
  read: MemoryState["read"];
  t: MemoryState["t"];
}) {
  return (
    <>
      {read.loading && <p role="status">{t("reading")}</p>}
      {read.error && <p role="alert">{read.error}</p>}
    </>
  );
}

function MemoryEditPane({
  memory,
  edit,
  feedback,
  check,
  scopeLabel,
}: {
  memory: MemoryState;
  edit: NonNullable<MemoryState["edit"]>;
  feedback: ReactNode;
  check?: () => void;
  scopeLabel: (scope: Scope) => string;
}) {
  if (edit.type !== "delete")
    return (
      <MemoryEditor
        {...memory}
        edit={edit}
        feedback={feedback}
        check={check}
        scopeLabel={scopeLabel}
      />
    );
  return (
    <MemoryDeleteConfirmation
      ref={memory.editorElement}
      item={edit.item}
      feedback={feedback}
      pending={memory.pending}
      locked={memory.locked}
      check={check}
      cancel={() => memory.closeEditor()}
      confirm={memory.deleteEdited}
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
    addItem,
    editItem,
    removeItem,
    changeScope,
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
  const noTarget = !project && cwd === undefined;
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
  function clearFiltersAndFocusSearch() {
    filters.clear();
    filters.searchElement.current?.focus();
  }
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
        <>
          <MemoryToolbar
            t={t}
            scope={scope}
            scopeLabel={scopeLabel}
            noTarget={noTarget}
            locked={locked}
            editing={Boolean(edit)}
            onAdd={addItem}
            onScope={changeScope}
          />
          <MemoryFilters
            t={t}
            filters={filters}
            onClearFilters={clearFiltersAndFocusSearch}
            refresh={
              <Tooltip>
                <Button
                  aria-label={t("refresh")}
                  disabled={noTarget || pending}
                  onClick={() => showPage(current?.cursors)}
                  variant="ghost"
                  isIconOnly
                  isPending={read.loading}
                  size="md"
                >
                  <Icon glyph={Refresh} size="md" />
                </Button>
                <Tooltip.Content>{t("refresh")}</Tooltip.Content>
              </Tooltip>
            }
          />
        </>
      }
    >
      <MemoryReadStatus read={read} t={t} />
      {edit && (
        <MemoryEditPane
          memory={memory}
          edit={edit}
          feedback={editFeedback}
          check={
            editorRecovery && (() => reconcile(editorRecovery.idempotencyKey))
          }
          scopeLabel={scopeLabel}
        />
      )}
      {(current || recordFeedback || recordRecovery) && (
        <>
          <MemoryReport
            canRestoreFocus={canRestoreFocus}
            page={current?.page}
            pageNumber={current?.cursors.length}
            summary={summary}
            search={filters.search}
            searchElement={filters.searchElement}
            status={filters.status}
            origin={filters.origin}
            pinned={filters.pinned}
            clearSearchAndFilters={() => {
              filters.setSearch("");
              clearFiltersAndFocusSearch();
            }}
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
            command={(method, input, intent) =>
              change(method, input, intent, "record")
            }
            t={t}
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

function MemoryToolbar({
  t,
  scope,
  scopeLabel,
  noTarget,
  locked,
  editing,
  onAdd,
  onScope,
}: {
  t: MemoryState["t"];
  scope: Scope;
  scopeLabel: (scope: Scope) => string;
  noTarget: boolean;
  locked: boolean;
  editing: boolean;
  onAdd(opener: HTMLElement): void;
  onScope(scope: Scope): void;
}) {
  return (
    <Toolbar label={t("nav.label")}>
      <Hang>
        <ToggleButtonGroup
          disabled={locked || editing}
          aria-label={t("segment.label")}
          disallowEmptySelection
          value={[scope]}
          onValueChange={([value]) =>
            value !== undefined && onScope(value as Scope)
          }
        >
          <ToggleButton value="project">
            {t(`segment.${scopeLabel("project")}`)}
          </ToggleButton>
          <ToggleButton value="user">{t("segment.user")}</ToggleButton>
        </ToggleButtonGroup>
      </Hang>
      <Button
        variant={editing ? "outline" : "primary"}
        size="md"
        disabled={locked || noTarget || editing}
        focusableWhenDisabled
        onClick={(event) => onAdd(event.currentTarget)}
      >
        <Icon glyph={Plus} size="sm" /> {t("add")}
      </Button>
    </Toolbar>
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
          {t("pages.previous")}
        </Button>
        <Button
          focusableWhenDisabled
          disabled={loading || pending || !nextCursor}
          onClick={(event) =>
            onPage([...cursors, nextCursor], event.currentTarget)
          }
          variant="ghost"
        >
          {t("pages.next")}
        </Button>
      </Toolbar>
    </PanelFooter>
  );
}

function MemoryFilters({
  t,
  filters: {
    searchElement,
    search,
    setSearch,
    open: filtersOpen,
    setOpen: setFiltersOpen,
    active: activeFilters,
    status,
    setStatus,
    origin,
    setOrigin,
    pinned,
    setPinned,
  },
  onClearFilters,
  refresh,
}: {
  t: MemoryState["t"];
  filters: MemoryFilterState;
  onClearFilters(): void;
  refresh: ReactNode;
}) {
  return (
    <FilterBar
      label={t("controls.label")}
      actions={refresh}
      search={
        <SearchField value={search} onClear={() => setSearch("")}>
          <SearchField.Group>
            <SearchField.SearchIcon />
            <SearchField.Input
              id="search"
              ref={searchElement}
              aria-label={t("search.label")}
              placeholder={t("search.placeholder")}
              onChange={(event) => setSearch(event.target.value)}
            />
            <SearchField.ClearButton aria-label={t("search.clear")} />
          </SearchField.Group>
        </SearchField>
      }
    >
      <Disclosure open={filtersOpen} onOpenChange={setFiltersOpen}>
        <Disclosure.Heading>
          <Disclosure.Trigger>
            {activeFilters
              ? t("filters.active", { n: activeFilters })
              : t("filters.title")}
            <Disclosure.Indicator />
          </Disclosure.Trigger>
          {activeFilters > 0 && (
            <Button size="sm" variant="ghost" onClick={onClearFilters}>
              {t("filters.clear")}
            </Button>
          )}
        </Disclosure.Heading>
        <Disclosure.Content>
          <Disclosure.Body>
            <Toolbar label={t("filters.label")}>
              <Select
                value={status}
                onValueChange={(value) => value !== null && setStatus(value)}
                items={STATUS_FILTERS.map((value) => ({
                  value,
                  label: t(`status.${value}`),
                }))}
              >
                <Select.Trigger aria-label={t("status.label")}>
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
              <Select
                value={origin}
                onValueChange={(value) => value !== null && setOrigin(value)}
                items={ORIGIN_FILTERS.map((value) => ({
                  value,
                  label: t(`origin.${value}`),
                }))}
              >
                <Select.Trigger aria-label={t("origin.label")}>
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
              <Checkbox checked={pinned} onCheckedChange={setPinned}>
                <Checkbox.Content>
                  <Checkbox.Control>
                    <Checkbox.Indicator />
                  </Checkbox.Control>
                  <Label>{t("pinned.only")}</Label>
                </Checkbox.Content>
              </Checkbox>
            </Toolbar>
          </Disclosure.Body>
        </Disclosure.Content>
      </Disclosure>
    </FilterBar>
  );
}

function MemoryEditor({
  t,
  edit,
  feedback,
  check,
  scopeLabel,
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
  scopeLabel: (value: Scope) => string;
}) {
  const title = edit.type === "add" ? t("add") : t("edit");
  const unchanged =
    edit.type === "update" && edit.content.trim() === edit.item.content;
  return (
    <RecordForm ref={editorElement} aria-label={title} data-focus-unit="">
      <RecordGroup>
        <RecordTitle>{title}</RecordTitle>
        {edit.type === "update" && (
          <RecordMeta>
            <span>{t(`scope.${scopeLabel(edit.item.scope)}`)}</span>
            <span>{edit.item.id}</span>
          </RecordMeta>
        )}
        <FormField>
          <TextArea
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
          {t("cancel")}
        </Button>
        <Button
          disabled={
            check ? pending : locked || !edit.content.trim() || unchanged
          }
          onClick={check ?? saveEdit}
          variant="primary"
          isPending={pending}
        >
          {check ? t("feedback.check") : t("save")}
        </Button>
      </FormActions>
    </RecordForm>
  );
}
