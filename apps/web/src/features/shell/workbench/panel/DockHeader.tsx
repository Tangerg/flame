import { useWorkspace } from "@/features/workspace/public/workspace";
import * as stylex from "@stylexjs/stylex";
import { useRef, type ComponentProps, type RefObject } from "react";
import { vocab, Button, Tooltip, Icon, CatalogPicker, type CatalogPickerGroup } from "@flame/ui";
import { type as typeStep, weight } from "@flame/ui/tokens.stylex";
import { iconGlyph, type IconName } from "@/ui/icons/index";
import { fileIconName } from "@/ui/icons/fileIcon";
import { ReturnButton } from "@/features/shell/workbench/panel/ReturnButton";
import {
  type AgentDockTab,
  AgentDockTabs,
  AgentDockCatalog,
  AgentSurfaceHeader,
} from "@/ui/agent/index";
import {
  openWorkspaceViewInDock,
  showWorkspaceDock,
  dockViewMarker,
  WORKSPACE_DOCK_CATALOG,
} from "@/features/workspace/public/navigation";
import { type ContextDockDestinationGroup } from "@/features/workspace/public/contextDockCatalog";
import { useT } from "@/lib/i18n/index";
import { shellStyles as sh } from "@/features/shell/workbench/shellStyles";
import { TASK_OVERVIEW_ID } from "./TaskOverview";

const styles = stylex.create({
  catalogTitle: {
    flex: 1,
    minWidth: 0,
    paddingInlineStart: "var(--dock-tab-inset)",
    fontWeight: weight.medium,
  },
});

export interface OpenDockPanel {
  label: string;
  filePath?: string;
}

function panelIcon(name: IconName = "panel-r") {
  return <Icon glyph={iconGlyph(name)} size="sm" {...stylex.props(vocab.muted)} />;
}

function useDockCatalogGroups(
  groups: ContextDockDestinationGroup[],
  openPanels: ReadonlyMap<string, OpenDockPanel>,
  currentViewId?: string,
): CatalogPickerGroup[] {
  const t = useT();
  type Item = CatalogPickerGroup["items"][number];
  const openItems = new Map<string, Item>();
  const catalog = groups.flatMap((group) => {
    const label = t(group.title);
    const items: Item[] = [];
    for (const destination of group.destinations) {
      const id = destination.viewId;
      const searchHint = destination.searchHint ? t(destination.searchHint) : undefined;
      const keywords = [
        id,
        group.id,
        label,
        ...(destination.title.unqualified ? [destination.title.unqualified] : []),
        ...(searchHint ? [searchHint] : []),
      ];
      const item = {
        id,
        label: destination.title.label,
        keywords,
        leading: panelIcon(destination.icon),
      };
      if (openPanels.has(id)) openItems.set(id, item);
      else items.push(item);
    }
    return items.length ? [{ id: group.id, label, items }] : [];
  });
  if (!openPanels.size) return catalog;
  const alreadyOpen = Array.from(openPanels, ([id, { label, filePath }]) => {
    const item = openItems.get(id);
    return {
      id,
      label,
      leading: filePath ? panelIcon(fileIconName(filePath)) : (item?.leading ?? panelIcon()),
      keywords: [...(item?.keywords ?? [id]), ...(filePath ? [filePath] : [])],
      active: id === currentViewId,
    };
  });
  return [{ id: "open", label: t("contextDock.group.open"), items: alreadyOpen }, ...catalog];
}

function WorkspaceViewPickerTrigger({
  "aria-label": label,
  ...props
}: ComponentProps<typeof Button>) {
  return (
    <Tooltip>
      <Button {...props} aria-label={label} variant="ghost" isIconOnly size="sm">
        <Icon glyph={iconGlyph("search")} size="sm" />
      </Button>
      <Tooltip.Content>{label}</Tooltip.Content>
    </Tooltip>
  );
}

export function WorkspaceViewPicker({
  triggerRef,
  groups,
  openPanels,
  activeViewId,
  onSelect,
}: {
  triggerRef: RefObject<HTMLButtonElement | null>;
  groups: ContextDockDestinationGroup[];
  openPanels: ReadonlyMap<string, OpenDockPanel>;
  activeViewId: string;
  onSelect: (viewId: string, origin?: HTMLElement) => void;
}) {
  const t = useT();
  const pickerGroups = useDockCatalogGroups(groups, openPanels, activeViewId);
  const label = t("dock.action.browse");

  return (
    <CatalogPicker
      groups={pickerGroups}
      label={label}
      placeholder={t("dock.picker.placeholder")}
      emptyLabel={t("dock.picker.empty")}
      clearLabel={t("common.clearSearch")}
      trigger={
        <WorkspaceViewPickerTrigger
          ref={triggerRef}
          aria-label={label}
          {...dockViewMarker(activeViewId)}
          className={stylex.props(sh.toEnd).className}
        />
      }
      onSelect={(item) => {
        if (item.id === activeViewId) {
          const trigger = triggerRef.current;
          const active = trigger?.ownerDocument.activeElement;
          if (
            trigger?.isConnected &&
            (!active ||
              active === trigger.ownerDocument.body ||
              active === trigger.ownerDocument.documentElement)
          ) {
            trigger.focus({ preventScroll: true });
          }
          return;
        }
        onSelect(item.id, triggerRef.current ?? undefined);
      }}
    />
  );
}

export function DockCatalogPage({
  groups,
  openPanels,
  searchRef,
}: {
  groups: ContextDockDestinationGroup[];
  openPanels: ReadonlyMap<string, OpenDockPanel>;
  searchRef: RefObject<HTMLInputElement | null>;
}) {
  const workspaceAccess = useWorkspace();

  const t = useT();
  return (
    <AgentDockCatalog
      groups={useDockCatalogGroups(groups, openPanels)}
      title={t("dock.catalog.title")}
      placeholder={t("dock.picker.placeholder")}
      emptyLabel={t("dock.picker.empty")}
      clearLabel={t("common.clearSearch")}
      searchRef={searchRef}
      onSelect={openWorkspaceViewInDock.bind(null, workspaceAccess)}
    />
  );
}

export function DockHeader({
  activeViewId,
  tabs,
  groups,
  openPanels,
  fallbackFocus,
  returnAction,
}: {
  activeViewId: string;
  tabs: AgentDockTab[];
  groups: ContextDockDestinationGroup[];
  openPanels: ReadonlyMap<string, OpenDockPanel>;
  fallbackFocus: () => HTMLElement | null;
  returnAction?: { label: string; onReturn: () => void };
}) {
  const workspaceAccess = useWorkspace();

  const t = useT();
  const pickerRef = useRef<HTMLButtonElement>(null);
  const showingCatalog = activeViewId === WORKSPACE_DOCK_CATALOG;
  const showingSummary = activeViewId === TASK_OVERVIEW_ID;
  return (
    <AgentSurfaceHeader divider={false}>
      {showingCatalog && (
        <span
          aria-hidden="true"
          {...stylex.props(styles.catalogTitle, vocab.truncate, typeStep.uiMd)}
        >
          {t("dock.catalog.title")}
        </span>
      )}
      <AgentDockTabs
        tabs={showingCatalog ? [] : tabs}
        ariaLabel={t("dock.tabs.label")}
        fallbackFocus={fallbackFocus}
        reorder={{
          onMove: (id, toIndex) => {
            const result = workspaceAccess.navigation.reorderDockView(id, toIndex);
            const tab = tabs.find((tab) => tab.id === id);
            return result && tab ? t("dock.tabs.moved", { title: tab.title, ...result }) : null;
          },
          handleLabel: (title) => t("dock.tabs.reorder", { title }),
          instructions: t("dock.tabs.reorderInstructions"),
          liftedLabel: (title) => t("dock.tabs.lifted", { title }),
          unchangedLabel: (title) => t("dock.tabs.positionKept", { title }),
          moveLeftLabel: t("dock.tabs.moveLeft"),
          moveRightLabel: t("dock.tabs.moveRight"),
        }}
      />
      {!showingSummary && (
        <>
          {returnAction && (
            <ReturnButton label={returnAction.label} onReturn={returnAction.onReturn} />
          )}
          <Tooltip>
            <Button
              aria-label={t("dock.action.expand")}
              onClick={() => showWorkspaceDock(workspaceAccess, "main")}
              variant="ghost"
              isIconOnly
              size="sm"
            >
              <Icon glyph={iconGlyph("maximize")} size="sm" />
            </Button>
            <Tooltip.Content>{t("dock.action.expand")}</Tooltip.Content>
          </Tooltip>
        </>
      )}
      {!showingCatalog && (
        <WorkspaceViewPicker
          triggerRef={pickerRef}
          groups={groups}
          openPanels={openPanels}
          activeViewId={activeViewId}
          onSelect={openWorkspaceViewInDock.bind(null, workspaceAccess)}
        />
      )}
    </AgentSurfaceHeader>
  );
}
