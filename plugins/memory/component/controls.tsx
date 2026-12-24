import { type Translate } from "@flame/component-sdk";
import { ListFilter, Plus } from "@flame/icons/react";
import {
  Button,
  Dropdown,
  FilterBar,
  Icon,
  SearchField,
  SegmentedControl,
  Tooltip,
} from "@flame/ui";
import { ORIGINS, type Filters } from "./useFilters";
import type { MemoryState } from "./useMemory";

export function Controls({
  memory: { place, scope, setScope, busy },
  filters,
  onAdd,
  t,
}: {
  memory: MemoryState;
  filters: Filters;
  onAdd(opener: HTMLElement): void;
  t: Translate;
}) {
  return (
    <FilterBar
      label={t("controls.label")}
      search={
        <SearchField
          ref={filters.field}
          aria-label={t("search")}
          placeholder={t("search")}
          clearLabel={t("common.clearSearch")}
          value={filters.search}
          onValueChange={filters.setSearch}
        />
      }
      actions={
        <Button
          variant="primary"
          disabled={busy}
          focusableWhenDisabled
          onClick={(event) => onAdd(event.currentTarget)}
        >
          <Icon glyph={Plus} size="sm" /> {t("add")}
        </Button>
      }
    >
      {place && (
        <SegmentedControl
          aria-label={t("segment.label")}
          value={scope}
          onValueChange={setScope}
        >
          <SegmentedControl.Item value="project">
            {t(`segment.${place}`)}
          </SegmentedControl.Item>
          <SegmentedControl.Item value="user">
            {t("segment.user")}
          </SegmentedControl.Item>
        </SegmentedControl>
      )}
      <FilterMenu filters={filters} t={t} />
    </FilterBar>
  );
}

function FilterMenu({
  filters: { active, origin, setOrigin, pinned, setPinned },
  t,
}: {
  filters: Filters;
  t: Translate;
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
        <Icon glyph={ListFilter} />
      </Tooltip.Button>
      <Dropdown.Popover placement="bottom end">
        <Dropdown.Menu aria-label={t("filters.label")}>
          <Dropdown.Section
            aria-label={t("origin.label")}
            selectionMode="single"
            selectedKeys={[origin]}
            onSelectionChange={([key]) => {
              const next = ORIGINS.find((value) => value === key);
              if (next) setOrigin(next);
            }}
          >
            {ORIGINS.map((value) => (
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
