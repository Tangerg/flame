import { type Translate } from "@flame/component-sdk";
import { Plus } from "@flame/icons/react";
import {
  Button,
  FilterBar,
  FilterMenu,
  Icon,
  SearchField,
  SegmentedControl,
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
  const { active, origin, setOrigin, pinned, setPinned } = filters;
  return (
    <FilterBar
      label={t("controls.label")}
      lists={
        place && (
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
        )
      }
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
        <>
          <FilterMenu
            label={
              active
                ? t("common.filtersActive", { n: active })
                : t("common.filters")
            }
            isActive={active > 0}
          >
            <FilterMenu.Choice
              label={t("origin.label")}
              value={origin}
              onValueChange={setOrigin}
              options={ORIGINS.map((value) => ({
                value,
                label: t(`origin.${value}`),
              }))}
            />
            <FilterMenu.Toggle isOn={pinned} onChange={setPinned}>
              {t("pinned.only")}
            </FilterMenu.Toggle>
          </FilterMenu>
          <Button
            variant="primary"
            disabled={busy}
            focusableWhenDisabled
            onClick={(event) => onAdd(event.currentTarget)}
          >
            <Icon glyph={Plus} size="sm" /> {t("add")}
          </Button>
        </>
      }
    />
  );
}
