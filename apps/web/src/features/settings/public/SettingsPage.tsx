import { useWorkspace } from "@/features/workspace/public/workspace";
import * as stylex from "@stylexjs/stylex";
import { useState, type KeyboardEvent, type ReactNode } from "react";
import { Waiting } from "@/ui/deferred";
import { SettingsNavigation } from "@/features/settings/ui/SettingsNavigation";
import {
  HeadingLevel,
  isConcealed,
  isFindKey,
  Panel,
  PanelHeader,
  searchWithWordSegmentation,
  SkeletonList,
} from "@flame/ui";
import { SettingsFieldFocus } from "@/features/settings/public/fieldFocus";
import { labelText, type MessageKey, useT } from "@/lib/i18n/index";
import { PluginBoundary } from "@/extensions/host/PluginBoundary";
import {
  closeWorkspaceView,
  openWorkspaceSettingsPane,
  useWorkspaceSettingsPaneTarget,
  WORKSPACE_SETTINGS_VIEW,
} from "@/features/workspace/public/navigation";
import { useSettingsPanes } from "@/features/settings/public/panes";
import { layout, space } from "@flame/ui/tokens.stylex";
const sp = stylex.create({
  frame: { maxWidth: "48rem", marginInlineStart: 0, "--layout-page-block": space.s5 },
  body: { display: "flex", flexDirection: "column", gap: layout.sectionGap, minWidth: 0 },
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
type SearchSelection = {
  paneId: string;
  entryId: string;
  field?: MessageKey;
  pendingFocus: boolean;
};

function searchEntryId({ paneId, field }: SettingResult): string {
  return field ? `${paneId}:${field}` : paneId;
}

function matchesSearchTerms(
  queryTerms: readonly string[],
  names: readonly string[],
  context: string,
) {
  const matchesName = (term: string) => names.some((name) => name.includes(term));
  return (
    queryTerms.some(matchesName) &&
    queryTerms.every((term) => matchesName(term) || context.includes(term))
  );
}

export function handleSettingsFind(event: KeyboardEvent<HTMLElement>) {
  if (event.defaultPrevented || !isFindKey(event.nativeEvent)) return;
  // The window owns its title bar and initial focus, but not portalled menus.
  if (!(event.target instanceof Node) || !event.currentTarget.contains(event.target)) return;
  const field = event.currentTarget.querySelector<HTMLInputElement>(
    '[data-slot="settings-rail"] input[role="combobox"]',
  );
  if (!field || isConcealed(field)) return;
  event.preventDefault();
  field.focus({ preventScroll: true });
  field.select();
}

export function SettingsPage() {
  const workspaceAccess = useWorkspace();

  const t = useT();
  const panes = useSettingsPanes();
  const targetPane = useWorkspaceSettingsPaneTarget();
  const [query, setQuery] = useState("");
  const [searchSelection, setSearchSelection] = useState<SearchSelection | null>(null);
  const normalizedQuery = query.trim().toLocaleLowerCase().replace(/\s+/gu, " ");
  const queryTerms = normalizedQuery.split(" ");

  const known = new Set(GROUPS.map((g) => g.id));
  const grouped = GROUPS.map((g) => ({
    ...g,
    label: t(g.labelKey),
    items: panes
      .filter((p) => (p.group && known.has(p.group) ? p.group : FALLBACK_GROUP) === g.id)
      .map((p) => ({
        id: p.id,
        label: labelText(p.label, t),
        fields: (p.searchFields ?? []).map((field) => {
          const key = typeof field === "string" ? field : field.key;
          const label = t(key);
          const keywords =
            typeof field === "string" ? [] : field.keywords.map((keyword) => t(keyword));
          return { key, label, terms: [label, ...keywords].map((term) => term.toLocaleLowerCase()) };
        }),
        terms: [
          labelText(p.label, t),
          ...(p.keywords ?? []).map((keyword) => labelText(keyword, t)),
        ].map((term) => term.toLocaleLowerCase()),
        content: (
          <SettingsPaneFrame title={labelText(p.label, t)}>
            <PluginBoundary plugin={`settings:${p.id}`} label={labelText(p.label, t)}>
              <Waiting value={<SkeletonList label={t("common.loading")} />}>
                <p.component />
              </Waiting>
            </PluginBoundary>
          </SettingsPaneFrame>
        ),
      })),
  })).filter((g) => g.items.length > 0);
  const allItems = grouped.flatMap((group) => group.items);
  const findSettings = (terms: readonly string[]) =>
    grouped.flatMap((group) =>
      group.items.flatMap((item) => {
        const groupName = group.label.toLocaleLowerCase();
        const paneName = item.label.toLocaleLowerCase();
        const fieldContext = `${groupName} ${paneName}`;
        const matches: SettingResult[] = item.fields
          .filter((field) => matchesSearchTerms(terms, field.terms, fieldContext))
          .map(({ key, label }) => ({
            paneId: item.id,
            label,
            context: item.label,
            field: key,
          }));
        if (
          paneName === normalizedQuery ||
          (matches.length === 0 && matchesSearchTerms(terms, item.terms, groupName))
        ) {
          matches.unshift({ paneId: item.id, label: item.label, context: group.label });
        }
        return matches;
      }),
    );
  const results = normalizedQuery ? searchWithWordSegmentation(queryTerms, findSettings) : [];
  const exactMatches = results.filter(({ label }) => label.toLocaleLowerCase() === normalizedQuery);
  const exactMatch = exactMatches.find(({ field }) => field !== undefined) ?? exactMatches[0];
  const displayed = exactMatch
    ? [exactMatch, ...results.filter((result) => result !== exactMatch)]
    : results;
  const selectedId = allItems.find((p) => p.id === targetPane)?.id;
  const selectedResult = searchSelection?.paneId === selectedId ? searchSelection : null;
  const pendingResult = selectedResult?.pendingFocus ? selectedResult : null;
  const acknowledgeFocus = () =>
    setSearchSelection((current) =>
      current === pendingResult && current ? { ...current, pendingFocus: false } : current,
    );
  const resetSearch = (next: string) => {
    setSearchSelection(null);
    setQuery(next);
  };
  const open = (result: SettingResult) => {
    setSearchSelection({
      paneId: result.paneId,
      entryId: searchEntryId(result),
      field: result.field,
      pendingFocus: true,
    });
    openWorkspaceSettingsPane(workspaceAccess, result.paneId);
  };

  return (
    <SettingsFieldFocus.Provider
      value={
        pendingResult?.field
          ? { key: pendingResult.field, acknowledge: acknowledgeFocus }
          : null
      }
    >
      <SettingsNavigation
        ariaLabel={t("settings.title")}
        groups={grouped}
        selectedId={selectedId}
        selectedEntryId={selectedResult?.entryId}
        onSearchPaneFocus={pendingResult && !pendingResult.field ? acknowledgeFocus : undefined}
        onOpen={(pane) => {
          setSearchSelection(null);
          openWorkspaceSettingsPane(workspaceAccess, pane);
        }}
        returnLabel={t("settings.backToList")}
        onReturn={() => {
          setSearchSelection(null);
          workspaceAccess.navigation.setSettingsPane(null);
        }}
        search={{
          value: query,
          onValueChange: resetSearch,
          onDismiss: () => closeWorkspaceView(workspaceAccess, WORKSPACE_SETTINGS_VIEW),
          placeholder: t("settings.searchPlaceholder"),
          clearLabel: t("common.clearSearch"),
          noResults: t("settings.search.empty", { query: query.trim() }),
          results: normalizedQuery
            ? displayed.map((result) => ({
                id: searchEntryId(result),
                label: result.label,
                context: result.context,
                open: () => open(result),
              }))
            : undefined,
        }}
      />
    </SettingsFieldFocus.Provider>
  );
}

function SettingsPaneFrame({ title, children }: { title: string; children: ReactNode }) {
  return (
    <HeadingLevel value={1}>
      <Panel
        label={title}
        className={stylex.props(sp.frame).className}
        header={<PanelHeader title={title} />}
      >
        <div {...stylex.props(sp.body)}>{children}</div>
      </Panel>
    </HeadingLevel>
  );
}
