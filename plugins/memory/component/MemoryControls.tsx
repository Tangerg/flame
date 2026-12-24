import { ListFilter, Plus, Refresh } from "@flame/icons/react";
import {
  Button,
  Dropdown,
  FilterBar,
  Icon,
  SearchField,
  SegmentedControl,
  Tooltip,
} from "@flame/ui";
import { type Scope } from "./types";
import { type useMemory } from "./useMemory";
import { ORIGIN_FILTERS, type MemoryFilterState } from "./useMemoryFilters";

type MemoryState = ReturnType<typeof useMemory>;

export function MemoryControls({
  t,
  filters,
  scope,
  scopeLabel,
  noTarget,
  locked,
  pending,
  read,
  current,
  edit,
  addItem,
  changeScope,
  showPage,
}: Pick<
  MemoryState,
  | "t"
  | "scope"
  | "locked"
  | "pending"
  | "read"
  | "current"
  | "edit"
  | "addItem"
  | "changeScope"
  | "showPage"
> & {
  filters: MemoryFilterState;
  scopeLabel: (scope: Scope) => string;
  noTarget: boolean;
}) {
  const editing = Boolean(edit);
  return (
    <FilterBar
      label={t("controls.label")}
      search={
        <SearchField
          value={filters.search}
          onClear={() => filters.setSearch("")}
        >
          <SearchField.Group>
            <SearchField.SearchIcon />
            <SearchField.Input
              id="search"
              ref={filters.searchElement}
              aria-label={t("search.label")}
              placeholder={t("search.placeholder")}
              onChange={(event) => filters.setSearch(event.target.value)}
            />
            <SearchField.ClearButton aria-label={t("common.clearSearch")} />
          </SearchField.Group>
        </SearchField>
      }
      actions={
        <>
          <Button
            variant={editing ? "outline" : "primary"}
            disabled={locked || noTarget || editing}
            focusableWhenDisabled
            onClick={(event) => addItem(event.currentTarget)}
          >
            <Icon glyph={Plus} size="sm" /> {t("add")}
          </Button>
          <Tooltip.Button
            aria-label={t("common.refresh")}
            disabled={noTarget || pending}
            onClick={() => showPage(current?.cursors)}
            variant="ghost"
            isIconOnly
            isPending={read.loading}
          >
            <Icon glyph={Refresh} size="md" />
          </Tooltip.Button>
        </>
      }
    >
      <SegmentedControl
        disabled={locked || editing}
        aria-label={t("segment.label")}
        value={scope}
        onValueChange={changeScope}
      >
        <SegmentedControl.Item value="project">
          {t(`segment.${scopeLabel("project")}`)}
        </SegmentedControl.Item>
        <SegmentedControl.Item value="user">
          {t("segment.user")}
        </SegmentedControl.Item>
      </SegmentedControl>
      <FilterMenu t={t} filters={filters} />
    </FilterBar>
  );
}

function FilterMenu({
  t,
  filters: { active, origin, setOrigin, pinned, setPinned },
}: {
  t: MemoryState["t"];
  filters: MemoryFilterState;
}) {
  return (
    <Dropdown>
      <Tooltip.Button
        aria-label={
          active ? t("filters.active", { n: active }) : t("filters.title")
        }
        variant={active ? "tertiary" : "ghost"}
        isIconOnly
      >
        <Icon glyph={ListFilter} size="md" />
      </Tooltip.Button>
      <Dropdown.Popover placement="bottom end">
        <Dropdown.Menu aria-label={t("filters.label")}>
          <Dropdown.Section
            aria-label={t("origin.label")}
            selectionMode="single"
            selectedKeys={[origin]}
            onSelectionChange={([key]) => {
              const next = ORIGIN_FILTERS.find((value) => value === key);
              if (next) setOrigin(next);
            }}
          >
            {ORIGIN_FILTERS.map((value) => (
              <Dropdown.Item key={value} id={value}>
                {t(`origin.${value}`)}
                <Dropdown.ItemIndicator />
              </Dropdown.Item>
            ))}
          </Dropdown.Section>
          <Dropdown.Section
            aria-label={t("pinned")}
            selectionMode="multiple"
            selectedKeys={pinned ? ["pinned"] : []}
            onSelectionChange={(keys) => setPinned(keys.has("pinned"))}
          >
            <Dropdown.Item id="pinned">
              {t("pinned.only")}
              <Dropdown.ItemIndicator />
            </Dropdown.Item>
          </Dropdown.Section>
        </Dropdown.Menu>
      </Dropdown.Popover>
    </Dropdown>
  );
}
