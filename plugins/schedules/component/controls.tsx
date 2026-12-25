import { useRef } from "react";
import type { Translate } from "@flame/component-sdk";
import { Plus } from "@flame/icons/react";
import {
  Dropdown,
  FilterBar,
  FilterMenu,
  Icon,
  SearchField,
  SplitButton,
  Toolbar,
} from "@flame/ui";
import { TEMPLATES, type Template } from "./templates";
import { STATUSES, type Filters } from "./useFilters";

export function Controls({
  filters,
  disabled,
  onAdd,
  t,
}: {
  filters: Filters;
  disabled: boolean;
  onAdd(opener: HTMLElement, template?: Template): void;
  t: Translate;
}) {
  const more = useRef<HTMLButtonElement>(null);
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
        <Toolbar label={t("actions.label")}>
          <FilterMenu
            label={
              filters.isActive
                ? t("common.filtersActive", { n: 1 })
                : t("common.filters")
            }
            isActive={filters.isActive}
          >
            <FilterMenu.Choice
              label={t("status.label")}
              value={filters.status}
              onValueChange={filters.setStatus}
              options={STATUSES.map((value) => ({
                value,
                label: t(`status.${value}`),
              }))}
            />
          </FilterMenu>
          <SplitButton
            disabled={disabled}
            focusableWhenDisabled
            onClick={(event) => onAdd(event.currentTarget)}
            menuLabel={t("new.template")}
            menuRef={more}
            menu={TEMPLATES.map((template) => (
              <Dropdown.Item
                key={template.id}
                onAfterClose={() => onAdd(more.current!, template)}
              >
                {t(`template.${template.id}.title`)}
              </Dropdown.Item>
            ))}
          >
            <Icon glyph={Plus} size="sm" /> {t("new")}
          </SplitButton>
        </Toolbar>
      }
    />
  );
}
