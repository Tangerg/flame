import { useWorkspace } from "@/features/workspace/public/workspace";
import * as stylex from "@stylexjs/stylex";
import { type ReactNode, type Ref } from "react";
import { Suspense, useRef, useState } from "react";
import { SkeletonList } from "@/ui/index";
import { TextButton } from "@/ui/index";
import { SettingsNavigation } from "@/features/settings/ui/SettingsNavigation";
import { Button, HeadingLevel, isImeKey, Panel, PanelHeader, SearchField } from "@flame/ui";
import { SettingsFieldFocus } from "@/features/settings/public/fieldFocus";
import { Icon } from "@/ui/index";
import { useT, type MessageKey, labelText } from "@/lib/i18n/index";
import { PluginBoundary } from "@/extensions/host/PluginBoundary";
import {
  openWorkspaceSettingsPane,
  useWorkspaceSettingsPaneTarget,
} from "@/features/workspace/public/navigation";
import { useSettingsPanes } from "@/features/settings/public/panes";
import { color, layout, space, type as typeStep } from "@flame/ui/tokens.stylex";
const sp = stylex.create({
  body: { display: "flex", flexDirection: "column", gap: layout.sectionGap, minWidth: 0 },
  // The search glyph shares the category labels' leading edge.
  searchField: { paddingInline: space.s2 },
  result: {
    width: "100%",
    minWidth: 0,
    justifyContent: "start",
    whiteSpace: "normal",
    minHeight: "var(--density-row-height)",
    height: "auto",
    textAlign: "start",
    overflowWrap: "anywhere",
  },
  trail: {
    display: "flex",
    alignItems: "baseline",
    columnGap: space.s1,
    rowGap: space.s0_5,
    flexWrap: "wrap",
    minWidth: 0,
  },
  category: { color: color.fgMuted },
  empty: {
    display: "flex",
    flexDirection: "column",
    alignItems: "flex-start",
    gap: space.s1_5,
    paddingInline: space.s2,
    paddingBlock: space.s3,
    color: color.fgMuted,
  },
});

const GROUPS: { id: string; labelKey: MessageKey }[] = [
  { id: "general", labelKey: "settings.group.general" },
  { id: "models", labelKey: "settings.group.models" },
  { id: "agent", labelKey: "settings.group.agent" },
  { id: "integrations", labelKey: "settings.group.integrations" },
  { id: "extensions", labelKey: "settings.group.extensions" },
  { id: "advanced", labelKey: "settings.group.advanced" },
];

const FALLBACK_GROUP = "advanced";

type FieldResult = { key: MessageKey; label: string };
type SettingResult = { paneId: string; paneLabel: string; field?: FieldResult };
type SearchSelection = { paneId: string; entryId: string; pendingField?: MessageKey };

function searchEntryId({ paneId, field }: SettingResult): string {
  return field ? `${paneId}:${field.key}` : paneId;
}

export function SettingsPage() {
  const workspaceAccess = useWorkspace();

  const t = useT();
  const panes = useSettingsPanes();
  const targetPane = useWorkspaceSettingsPaneTarget();
  const [query, setQuery] = useState("");
  const [searchSelection, setSearchSelection] = useState<SearchSelection | null>(null);
  const searchRef = useRef<HTMLInputElement>(null);
  const normalizedQuery = query.trim().toLocaleLowerCase();

  const known = new Set(GROUPS.map((g) => g.id));
  const grouped = GROUPS.map((g) => ({
    ...g,
    label: t(g.labelKey),
    items: panes
      .filter((p) => (p.group && known.has(p.group) ? p.group : FALLBACK_GROUP) === g.id)
      .map((p) => ({
        id: p.id,
        label: labelText(p.label, t),
        fields: (p.searchFields ?? []).map((key) => ({ key, label: t(key) })),
        terms: [
          labelText(p.label, t),
          ...(p.description ? [t(p.description)] : []),
          ...(p.keywords ?? []).map((keyword) => labelText(keyword, t)),
        ].map((term) => term.toLocaleLowerCase()),
        content: (
          <SettingsPaneFrame
            title={labelText(p.label, t)}
            description={p.description ? t(p.description) : undefined}
          >
            <PluginBoundary plugin={`settings:${p.id}`} label={labelText(p.label, t)}>
              <Suspense fallback={<SkeletonList count={4} label={t("common.loading")} />}>
                <p.component />
              </Suspense>
            </PluginBoundary>
          </SettingsPaneFrame>
        ),
      })),
  })).filter((g) => g.items.length > 0);
  const allItems = grouped.flatMap((group) => group.items);
  const results = normalizedQuery
    ? allItems.flatMap<SettingResult>((item) => {
        const pane = { paneId: item.id, paneLabel: item.label };
        const fields = item.fields.filter(({ label }) =>
          label.toLocaleLowerCase().includes(normalizedQuery),
        );
        if (fields.length) return fields.map((field) => ({ ...pane, field }));
        return item.terms.some((term) => term.includes(normalizedQuery)) ? [pane] : [];
      })
    : [];
  const exactField = results.find(
    ({ field }) => field?.label.toLocaleLowerCase() === normalizedQuery,
  );
  const displayed = exactField
    ? [exactField, ...results.filter((result) => result !== exactField)]
    : results;
  const selectedId = allItems.find((p) => p.id === targetPane)?.id;
  const selectedResult = searchSelection?.paneId === selectedId ? searchSelection : null;
  const resetSearch = (next: string) => {
    setSearchSelection(null);
    setQuery(next);
  };
  const open = (result: SettingResult) => {
    setSearchSelection({
      paneId: result.paneId,
      entryId: searchEntryId(result),
      pendingField: result.field?.key,
    });
    openWorkspaceSettingsPane(workspaceAccess, result.paneId);
  };

  return (
    <SettingsFieldFocus.Provider
      value={
        selectedResult?.pendingField
          ? {
              key: selectedResult.pendingField,
              acknowledge: () =>
                setSearchSelection((current) =>
                  current === selectedResult ? { ...current, pendingField: undefined } : current,
                ),
            }
          : null
      }
    >
      <SettingsNavigation
        ariaLabel={t("settings.title")}
        groups={grouped}
        selectedId={selectedId}
        selectedEntryId={selectedResult?.entryId}
        onOpen={(pane) => {
          setSearchSelection(null);
          openWorkspaceSettingsPane(workspaceAccess, pane);
        }}
        returnLabel={t("settings.backToList")}
        onReturn={() => {
          setSearchSelection(null);
          workspaceAccess.navigation.setSettingsPane(null);
        }}
        results={
          !normalizedQuery
            ? undefined
            : displayed.length
              ? displayed.map((result) => (
                  <Button
                    key={searchEntryId(result)}
                    size="sm"
                    variant="ghost"
                    styles={sp.result}
                    data-settings-entry={searchEntryId(result)}
                    onClick={() => open(result)}
                  >
                    {result.field ? (
                      <span {...stylex.props(sp.trail)}>
                        <span {...stylex.props(sp.category)}>{result.paneLabel}</span>
                        <Icon name="chevron-right" size="xs" />
                        <span>{result.field.label}</span>
                      </span>
                    ) : (
                      result.paneLabel
                    )}
                  </Button>
                ))
              : (
                  <div role="status" {...stylex.props(sp.empty, typeStep.uiSm)}>
                    <span>{t("settings.search.empty", { query: query.trim() })}</span>
                    <TextButton
                      tone="accent"
                      onClick={() => {
                        resetSearch("");
                        searchRef.current?.focus();
                      }}
                    >
                      {t("common.clearSearch")}
                    </TextButton>
                  </div>
                )
        }
        railHeader={
          <SettingsRailHeader
            ref={searchRef}
            query={query}
            onQueryChange={resetSearch}
            onSubmit={() => {
              if (displayed[0]) open(displayed[0]);
            }}
            searchPlaceholder={t("settings.searchPlaceholder")}
          />
        }
      />
    </SettingsFieldFocus.Provider>
  );
}

function SettingsPaneFrame({
  title,
  description,
  children,
}: {
  title: string;
  description?: ReactNode;
  children: ReactNode;
}) {
  return (
    <HeadingLevel value={1}>
      <Panel
        label={title}
        style={{ maxWidth: "48rem" }}
        header={<PanelHeader title={title} description={description} />}
      >
        <div {...stylex.props(sp.body)}>{children}</div>
      </Panel>
    </HeadingLevel>
  );
}

function SettingsRailHeader({
  ref,
  query,
  onQueryChange,
  onSubmit,
  searchPlaceholder,
}: {
  ref: Ref<HTMLInputElement>;
  query: string;
  onQueryChange: (value: string) => void;
  onSubmit: () => void;
  searchPlaceholder: string;
}) {
  const t = useT();
  return (
    <SearchField
      ref={ref}
      size="lg"
      value={query}
      onChange={(event) => onQueryChange(event.target.value)}
      onClear={() => onQueryChange("")}
      clearLabel={t("common.clearSearch")}
      onKeyDown={(event) => {
        if (event.key !== "Enter" || isImeKey(event.nativeEvent)) return;
        // Focus can move during submission, before the browser handles Enter.
        event.preventDefault();
        onSubmit();
      }}
      placeholder={searchPlaceholder}
      aria-label={searchPlaceholder}
      styles={sp.searchField}
    />
  );
}
