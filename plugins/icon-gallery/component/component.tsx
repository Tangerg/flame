import { useState } from "react";
import { icons } from "@flame/icons/catalog";
import * as Drawings from "@flame/icons/react";
import { type PluginComponentProps, useTranslator } from "@flame/component-sdk";
import {
  Metadata,
  EmptyState,
  PanelSection,
  Select,
  Panel,
  PanelHeader,
  SearchField,
  Tile,
  TileGrid,
  FilterBar,
  ListBox,
} from "@flame/ui";
import { en } from "./locales/en";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { de } from "./locales/de";

const CATALOGS = { en, zh, "zh-TW": zhTW, ja, ko, es, fr, de };

const catalog = icons.map((icon) => {
  const Drawing = Drawings[icon.component as keyof typeof Drawings];
  if (!Drawing)
    throw new Error(`icon export is unavailable: ${icon.component}`);
  return {
    ...icon,
    Drawing,
    search: [icon.name, icon.component, icon.label, icon.group, ...icon.tags]
      .join(" ")
      .toLocaleLowerCase(),
  };
});

const groups = [...new Set(catalog.map((icon) => icon.group))];

export function Gallery({ locale }: PluginComponentProps) {
  const t = useTranslator(CATALOGS, locale);
  const [filter, setFilter] = useState("");
  const [group, setGroup] = useState("");
  const query = filter.trim().toLocaleLowerCase();
  const visible = catalog.filter(
    (icon) => (!group || icon.group === group) && icon.search.includes(query),
  );
  return (
    <Panel
      label={t("panel.title")}
      header={<PanelHeader title={t("panel.title")} />}
      controls={
        <FilterBar
          label={t("filters.label")}
          search={
            <SearchField value={filter} onClear={() => setFilter("")}>
              <SearchField.Group>
                <SearchField.SearchIcon />
                <SearchField.Input
                  aria-label={t("filter.label")}
                  placeholder={t("filter.placeholder")}
                  onChange={(event) => setFilter(event.target.value)}
                />
                <SearchField.ClearButton
                  aria-label={t("common.clearFilters")}
                />
              </SearchField.Group>
            </SearchField>
          }
        >
          <Select
            value={group}
            onValueChange={(value) => value !== null && setGroup(value)}
            items={[
              { value: "", label: t("category.all") },
              ...groups.map((value) => ({ value, label: value })),
            ]}
          >
            <Select.Trigger aria-label={t("category.label")}>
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
      }
    >
      <Metadata role="status">
        {visible.length === catalog.length
          ? t("section.count", { count: catalog.length })
          : t("counts", { visible: visible.length, total: catalog.length })}
      </Metadata>
      {groups.map((category) => {
        const items = visible.filter((icon) => icon.group === category);
        if (!items.length) return null;
        return (
          <PanelSection
            key={category}
            title={category}
            description={t("section.count", { count: items.length })}
          >
            <TileGrid aria-label={t("section.aria", { category })}>
              {items.map(({ Drawing, ...icon }) => (
                <Tile
                  key={icon.name}
                  title={icon.label}
                  visual={<Drawing size={24} />}
                >
                  <strong>{icon.label}</strong>
                  <Metadata>
                    <code>{icon.component}</code>
                    <br />
                    <code>{icon.name}</code>
                  </Metadata>
                </Tile>
              ))}
            </TileGrid>
          </PanelSection>
        );
      })}
      {!visible.length && <EmptyState title={t("empty.title")} />}
    </Panel>
  );
}
