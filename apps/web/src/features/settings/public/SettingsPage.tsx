import { useWorkspace } from "@/features/workspace/public/workspace";
import * as stylex from "@stylexjs/stylex";
import { type ReactNode, type Ref } from "react";
import { Suspense, useRef, useState } from "react";
import { SkeletonList } from "@/ui/index";
import { TextButton } from "@/ui/index";
import { SettingsNavigation } from "@/features/settings/ui/SettingsNavigation";
import { HeadingLevel, isImeKey, Panel, PanelHeader, SearchField } from "@flame/ui";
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

export function SettingsPage() {
  const workspaceAccess = useWorkspace();

  const t = useT();
  const panes = useSettingsPanes();
  const targetPane = useWorkspaceSettingsPaneTarget();
  const [query, setQuery] = useState("");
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
  const matches = (item: { id: string }) =>
    !normalizedQuery ||
    (allItems.find((candidate) => candidate.id === item.id)?.terms ?? []).some((term) =>
      term.includes(normalizedQuery),
    );
  const firstMatch = allItems.find(matches)?.id;
  const selectedId = allItems.find((p) => p.id === targetPane)?.id;

  return (
    <SettingsNavigation
      ariaLabel={t("settings.title")}
      groups={grouped}
      selectedId={selectedId}
      onOpen={(pane) => openWorkspaceSettingsPane(workspaceAccess, pane)}
      returnLabel={t("settings.backToList")}
      onReturn={() => workspaceAccess.navigation.setSettingsPane(null)}
      railFilter={matches}
      railEmpty={
        <div role="status" {...stylex.props(sp.empty, typeStep.uiSm)}>
          <span>{t("settings.search.empty", { query: query.trim() })}</span>
          <TextButton
            tone="accent"
            onClick={() => {
              setQuery("");
              searchRef.current?.focus();
            }}
          >
            {t("common.clearSearch")}
          </TextButton>
        </div>
      }
      railHeader={
        <SettingsRailHeader
          ref={searchRef}
          query={query}
          onQueryChange={setQuery}
          onSubmit={() => {
            if (firstMatch) openWorkspaceSettingsPane(workspaceAccess, firstMatch);
          }}
          searchPlaceholder={t("settings.searchPlaceholder")}
        />
      }
    />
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
      <Panel label={title} header={<PanelHeader title={title} description={description} />}>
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
        if (event.key === "Enter" && !isImeKey(event.nativeEvent)) onSubmit();
      }}
      placeholder={searchPlaceholder}
      aria-label={searchPlaceholder}
      styles={sp.searchField}
    />
  );
}
