import { BookOpen } from "@flame/icons/react";
import { type Translate } from "@flame/component-sdk";
import {
  Button,
  EmptyState,
  SearchField,
  FilterBar,
  Hang,
  Toolbar,
  ToggleButtonGroup,
  ToggleButton,
} from "@flame/ui";
import { type SkillSnapshot, type Target } from "./types";
import { SECTION_VALUES, type SkillsState } from "./useSkills";

export function catalogSummary(
  snapshot: SkillSnapshot | undefined,
  matching: number,
  count: number,
  t: Translate,
) {
  if (!snapshot) return;
  const target = snapshot.type;
  return matching < count
    ? t(`summary.matching.${target}`, { matching, count })
    : t(`summary.${target}`, { count });
}

export function SkillCatalogControls({
  t,
  target,
  busy,
  loading,
  unavailable,
  searchField,
  search,
  onNavigate,
  onSearch,
  onRefresh,
}: {
  t: Translate;
  target: Target;
  busy: boolean;
  loading: boolean;
  unavailable: boolean;
  searchField: SkillsState["search"]["field"];
  search: string;
  onNavigate(target: Target): void;
  onSearch(value: string): void;
  onRefresh(): void;
}) {
  return (
    <>
      <Toolbar label={t("nav.label")}>
        <Hang>
          <ToggleButtonGroup
            disabled={busy}
            aria-label={t("nav.catalog")}
            disallowEmptySelection
            value={[target]}
            onValueChange={([value]) =>
              value !== undefined && onNavigate(value as Target)
            }
          >
            {SECTION_VALUES.map((value) => (
              <ToggleButton key={value} value={value}>
                {t(`tab.${value}`)}
              </ToggleButton>
            ))}
          </ToggleButtonGroup>
        </Hang>
      </Toolbar>
      <FilterBar
        label={t("controls.label")}
        search={
          <SearchField
            value={search}
            onClear={() => onSearch("")}
            disabled={unavailable}
          >
            <SearchField.Group>
              <SearchField.SearchIcon />
              <SearchField.Input
                ref={searchField}
                id="search"
                aria-label={t("search.label")}
                placeholder={t("search.placeholder")}
                onChange={(event) => onSearch(event.target.value)}
              />
              <SearchField.ClearButton aria-label={t("search.clear")} />
            </SearchField.Group>
          </SearchField>
        }
        actions={
          <Button
            disabled={busy}
            onClick={onRefresh}
            variant="ghost"
            size="md"
            isPending={loading}
          >
            {t("refresh")}
          </Button>
        }
      />
    </>
  );
}

export function catalogDescription(
  t: Translate,
  target: Target,
  workspace: unknown,
): string | false {
  // The personal library is read without a workspace.
  return target !== "library" && !workspace && t("section.selectWorkspace");
}

export function SkillEmptyState({
  t,
  type,
  filtered,
}: {
  t: Translate;
  type: Target;
  filtered: boolean;
}) {
  const review = type === "review";
  const state = filtered ? "filtered" : "none";
  return (
    <EmptyState
      icon={BookOpen}
      size="compact"
      title={t(review ? `empty.review.${state}.title` : `empty.${state}.title`)}
    />
  );
}
