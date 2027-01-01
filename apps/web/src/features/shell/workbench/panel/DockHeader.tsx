import * as stylex from "@stylexjs/stylex";
import { useRef } from "react";
import {
  activeViewTab,
  Icon,
  Tooltip,
  ViewMenu,
  ViewTabs,
  type ViewGroup,
  type ViewTab,
} from "@flame/ui";
import { iconGlyph } from "@/ui/icons/index";
import { ReturnButton } from "./ReturnButton";
import { AgentSurfaceHeader, retainDraftFocus } from "@/ui/agent/index";
import { useComposer } from "@/features/composer/public/composer";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { useT } from "@/lib/i18n/index";
import { shellStyles as sh } from "@/features/shell/workbench/shellStyles";

export function DockHeader({
  tabs,
  offers,
  filling,
  canFill,
  fallbackFocus,
  returnAction,
}: {
  tabs: readonly ViewTab[];
  offers: readonly ViewGroup[];
  filling: boolean;
  /** Both arrangements are possible, so the Dock can change between them. */
  canFill: boolean;
  fallbackFocus: () => HTMLElement | null;
  returnAction?: { label: string; onReturn: () => void };
}) {
  const { navigation } = useWorkspace();
  const { captureEditorFocusReturn } = useComposer();
  const draftReturn = useRef<(() => boolean) | null>(null);
  const resumeDraft = () => {
    const restore = draftReturn.current;
    draftReturn.current = null;
    return restore?.() ?? false;
  };
  const menuFocus = (button: HTMLButtonElement, opened: string | undefined) => {
    if (resumeDraft()) return false;
    return (opened !== undefined && activeViewTab(button)) || true;
  };
  const t = useT();
  return (
    <AgentSurfaceHeader
      place="dock"
      onPointerDownCapture={({ currentTarget, target }) => {
        // Capture before the press moves focus. Events from a menu portal belong to that visit.
        if (!currentTarget.contains(target as Node)) return;
        const origin = currentTarget.ownerDocument.activeElement;
        draftReturn.current =
          origin instanceof HTMLElement ? captureEditorFocusReturn(origin) : null;
      }}
      onKeyDownCapture={({ currentTarget, target }) => {
        if (currentTarget.contains(target as Node)) draftReturn.current = null;
      }}
    >
      <ViewTabs.List
        tabs={tabs}
        label={t("dock.tabs.label")}
        allLabel={t("dock.tabs.switch")}
        fallbackFocus={fallbackFocus}
        restoreFocus={resumeDraft}
        onMouseDown={retainDraftFocus}
        closeLabel={(title) => t("dock.tabs.close", { title })}
        onClose={(id) => navigation.closeDockView(id)}
        onOpen={(id) => {
          // A draft in hand keeps the caret while its writer looks something up.
          if (!draftReturn.current) navigation.openDockView(id);
        }}
        closeOthers={{
          label: t("dock.tabs.closeOthers"),
          onClick: (id) => navigation.closeOtherDockViews(id),
        }}
        closeAll={{ label: t("dock.tabs.closeAll"), onClick: () => navigation.closeAllDockViews() }}
        pin={{ label: t("dock.tabs.pinFile"), onClick: (id) => navigation.pinFileView(id) }}
        reorder={{
          onMove: (id, toIndex) => {
            const result = navigation.reorderDockView(id, toIndex);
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
      {tabs.length > 0 && (
        <ViewMenu
          label={t("dock.action.add")}
          groups={offers}
          finalFocus={menuFocus}
          onOpen={navigation.openDockView}
        />
      )}
      <span {...stylex.props(sh.spacer)} />
      {returnAction && <ReturnButton label={returnAction.label} onReturn={returnAction.onReturn} />}
      {canFill && (
        <Tooltip.Button
          placement="bottom"
          aria-label={t(filling ? "workspace.view.openBeside" : "dock.action.expand")}
          onClick={() => navigation.fillWithDock(!filling)}
          variant="ghost"
          isIconOnly
          size="sm"
        >
          <Icon glyph={iconGlyph(filling ? "minimize" : "maximize")} />
        </Tooltip.Button>
      )}
    </AgentSurfaceHeader>
  );
}
