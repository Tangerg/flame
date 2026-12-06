import { useWorkspace } from "@/features/workspace/public/workspace";
import * as stylex from "@stylexjs/stylex";
import { Suspense, useState, type ReactNode } from "react";
import { SkeletonList } from "@/ui/index";
import { SettingsNavigation } from "@/features/settings/ui/SettingsNavigation";
import { Button, HeadingLevel, isImeKey, Panel, PanelHeader, SearchField } from "@flame/ui";
import { SettingsFieldFocus } from "@/features/settings/public/fieldFocus";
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
    flexWrap: "wrap",
    columnGap: space.s2,
    rowGap: space.s0_5,
  },
  resultContext: {
    maxInlineSize: "100%",
    marginInlineStart: "auto",
    color: color.fgMuted,
    textAlign: "end",
  },
  empty: {
    paddingInline: space.s2,
    paddingBlock: space.s3,
    color: color.fgMuted,
    overflowWrap: "anywhere",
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

type SettingResult = { paneId: string; label: string; context: string; field?: MessageKey };
type SearchSelection = { paneId: string; entryId: string; pendingField?: MessageKey };

function searchEntryId({ paneId, field }: SettingResult): string {
  return field ? `${paneId}:${field}` : paneId;
}

export function SettingsPage() {
  const workspaceAccess = useWorkspace();

  const t = useT();
  const panes = useSettingsPanes();
  const targetPane = useWorkspaceSettingsPaneTarget();
  const [query, setQuery] = useState("");
  const [searchSelection, setSearchSelection] = useState<SearchSelection | null>(null);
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
    ? grouped.flatMap((group) =>
        group.items.flatMap((item) => {
          const matches: SettingResult[] = item.fields
            .filter(({ label }) => label.toLocaleLowerCase().includes(normalizedQuery))
            .map(({ key, label }) => ({
              paneId: item.id,
              label,
              context: item.label,
              field: key,
            }));
          if (
            item.label.toLocaleLowerCase() === normalizedQuery ||
            (matches.length === 0 && item.terms.some((term) => term.includes(normalizedQuery)))
          ) {
            matches.unshift({ paneId: item.id, label: item.label, context: group.label });
          }
          return matches;
        }),
      )
    : [];
  const exactMatches = results.filter(({ label }) => label.toLocaleLowerCase() === normalizedQuery);
  const exactMatch = exactMatches.find(({ field }) => field !== undefined) ?? exactMatches[0];
  const displayed = exactMatch
    ? [exactMatch, ...results.filter((result) => result !== exactMatch)]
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
      pendingField: result.field,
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
              ? displayed.map((result) => {
                  const id = searchEntryId(result);
                  const current = id === selectedResult?.entryId;
                  return (
                    <Button
                      key={id}
                      size="sm"
                      variant="ghost"
                      shape="row"
                      styles={sp.result}
                      active={current}
                      aria-current={current ? "location" : undefined}
                      data-settings-entry={id}
                      onClick={() => open(result)}
                    >
                      <span>{result.label}</span>
                      <span {...stylex.props(sp.resultContext, typeStep.uiXs)}>{result.context}</span>
                    </Button>
                  );
                })
              : (
                  <p role="status" {...stylex.props(sp.empty, typeStep.uiSm)}>
                    {t("settings.search.empty", { query: query.trim() })}
                  </p>
                )
        }
        railHeader={
          <SettingsRailHeader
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
  query,
  onQueryChange,
  onSubmit,
  searchPlaceholder,
}: {
  query: string;
  onQueryChange: (value: string) => void;
  onSubmit: () => void;
  searchPlaceholder: string;
}) {
  const t = useT();
  return (
    <SearchField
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
