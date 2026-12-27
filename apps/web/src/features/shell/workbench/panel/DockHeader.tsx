import * as stylex from "@stylexjs/stylex";
import { useRef } from "react";
import { Icon, Tooltip } from "@flame/ui";
import { iconGlyph } from "@/ui/icons/index";
import { ReturnButton } from "@/features/shell/workbench/panel/ReturnButton";
import {
  AgentDockMenu,
  type AgentDockTab,
  AgentDockTabs,
  AgentSurfaceHeader,
} from "@/ui/agent/index";
import { useComposer } from "@/features/composer/public/composer";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { type DockOffers } from "@/features/workspace/public/views";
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
  tabs: AgentDockTab[];
  offers: DockOffers;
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
  const t = useT();
  return (
    <AgentSurfaceHeader
      divider={false}
      corner={filling ? "window" : undefined}
      className="agent-dock-header"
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
      <AgentDockTabs
        tabs={tabs}
        ariaLabel={t("dock.tabs.label")}
        fallbackFocus={fallbackFocus}
        resumeDraft={resumeDraft}
        overflowMenu={
          <AgentDockMenu
            label={t("dock.tabs.switch")}
            tabs={tabs}
            resumeDraft={resumeDraft}
            onOpen={navigation.selectDockView}
          />
        }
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
        <AgentDockMenu
          label={t("dock.action.add")}
          groups={[offers.everyday, offers.occasional].filter(({ length }) => length > 0)}
          resumeDraft={resumeDraft}
          onOpen={navigation.addDockView}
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
