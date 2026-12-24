import { useRef } from "react";
import { CalendarClock, Refresh, Plus, ChevronDown } from "@flame/icons/react";
import {
  Button,
  EmptyState,
  PanelFooter,
  Dropdown,
  Icon,
  SearchField,
  FilterBar,
  RecordMeta,
  Select,
  Toolbar,
  Tooltip,
  ListBox,
} from "@flame/ui";
import { templates } from "./templates";
import {
  type ScheduleState,
  type Translate,
  SCHEDULE_FILTERS,
} from "./useSchedules";

export function ScheduleControls({
  t,
  searchElement,
  search,
  filterPage,
  status,
  add,
  read,
  busy,
  refresh,
}: Pick<
  ScheduleState,
  | "t"
  | "searchElement"
  | "search"
  | "filterPage"
  | "status"
  | "add"
  | "read"
  | "busy"
  | "refresh"
>) {
  const templatesTrigger = useRef<HTMLButtonElement>(null);
  return (
    <FilterBar
      label={t("controls.label")}
      search={
        <SearchField value={search} onClear={() => filterPage("")}>
          <SearchField.Group>
            <SearchField.SearchIcon />
            <SearchField.Input
              ref={searchElement}
              aria-label={t("search.label")}
              placeholder={t("search.placeholder")}
              onChange={(event) => filterPage(event.target.value)}
            />
            <SearchField.ClearButton aria-label={t("common.clearSearch")} />
          </SearchField.Group>
        </SearchField>
      }
      actions={
        <Toolbar label={t("actions.label")}>
          <Button
            variant="primary"
            disabled={busy}
            focusableWhenDisabled
            onClick={(event) => add(event.currentTarget)}
          >
            <Icon glyph={Plus} size="sm" /> {t("add")}
          </Button>
          <Dropdown>
            <Button
              ref={templatesTrigger}
              aria-label={t("templates.label")}
              disabled={busy}
              focusableWhenDisabled
              variant="ghost"
            >
              {t("templates.trigger")} <Icon glyph={ChevronDown} size="sm" />
            </Button>
            <Dropdown.Popover
              placement="bottom start"
              aria-label={t("templates.label")}
            >
              <Dropdown.Menu>
                {templates.map((template) => (
                  <Dropdown.Item
                    key={template.id}
                    onClick={() => add(templatesTrigger.current!, template)}
                  >
                    {t(`template.${template.id}.title`)}
                  </Dropdown.Item>
                ))}
              </Dropdown.Menu>
            </Dropdown.Popover>
          </Dropdown>
          <Tooltip.Button
            aria-label={t("common.refresh")}
            onClick={() => void refresh()}
            variant="ghost"
            isIconOnly
            isPending={read.loading}
          >
            <Icon glyph={Refresh} size="md" />
          </Tooltip.Button>
        </Toolbar>
      }
    >
      <Select
        value={status}
        onValueChange={(value) => value !== null && filterPage(search, value)}
        items={SCHEDULE_FILTERS.map((value) => ({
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
    </FilterBar>
  );
}

// An empty page says why: the filters hid its rows, a later page ran out, or
// nothing is scheduled yet.
export function ScheduleCatalogEmpty({
  t,
  filtered,
  paginated,
  onClearFilters,
}: {
  t: Translate;
  filtered: boolean;
  paginated: boolean;
  onClearFilters(): void;
}) {
  if (filtered)
    return (
      <EmptyState
        icon={CalendarClock}
        size="compact"
        title={t("empty.filtered.title")}
        action={
          <Button onClick={onClearFilters} variant="tertiary">
            {t("common.clearFilters")}
          </Button>
        }
      />
    );
  if (paginated)
    return (
      <EmptyState
        icon={CalendarClock}
        size="compact"
        title={t("empty.page.title")}
      />
    );
  return (
    <EmptyState
      icon={CalendarClock}
      size="compact"
      title={t("empty.none.title")}
    />
  );
}

export function SchedulePager({
  t,
  position,
  cursors,
  nextCursor,
  loading,
  busy,
  onPage,
}: {
  t: Translate;
  position: ScheduleState["pagePosition"];
  cursors: readonly string[];
  nextCursor: string | undefined;
  loading: boolean;
  busy: boolean;
  onPage(cursors: string[], control: HTMLElement): void;
}) {
  return (
    <PanelFooter>
      <Toolbar label={t("pages.label")}>
        <Button
          focusableWhenDisabled={!busy}
          disabled={loading || busy || !cursors.length}
          onClick={(event) => onPage(cursors.slice(0, -1), event.currentTarget)}
          variant="ghost"
        >
          {t("common.previousPage")}
        </Button>
        <span ref={position} tabIndex={-1}>
          <RecordMeta>
            {t("common.page", { page: cursors.length + 1 })}
          </RecordMeta>
        </span>
        <Button
          focusableWhenDisabled={!busy}
          disabled={loading || busy || !nextCursor}
          onClick={(event) =>
            onPage([...cursors, nextCursor!], event.currentTarget)
          }
          variant="ghost"
        >
          {t("common.nextPage")}
        </Button>
      </Toolbar>
    </PanelFooter>
  );
}
