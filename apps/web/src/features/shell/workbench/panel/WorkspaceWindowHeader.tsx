import * as stylex from "@stylexjs/stylex";
import type { KeyboardEventHandler, ReactNode, Ref } from "react";
import { vocab, Button, Tooltip, Icon } from "@flame/ui";
import { space, type as typeStep, weight } from "@flame/ui/tokens.stylex";
import { closeSurfaceMarker } from "@/features/command/public/closeSurface";
import { useT } from "@/lib/i18n/index";
import { iconGlyph } from "@/ui/icons/index";
import { AgentSurfaceHeader } from "@/ui/agent/index";
import { ReturnButton } from "./ReturnButton";
const styles = stylex.create({
  title: { minWidth: 0, flex: 1, fontWeight: weight.medium },
  titleSlot: {
    display: { default: "flex", ":empty": "none" },
    alignItems: "center",
    gap: space.s2,
  },
  defaultTitle: {
    display: {
      default: null,
      ":is([data-slot='workspace-window-title-slot']:not(:empty) + [data-window-title])": "none",
    },
  },
  actions: { display: "flex", alignItems: "center", flexShrink: 0, gap: space.s0_5 },
});

type WorkspaceWindowExit =
  { kind: "close"; onClose: () => void } | { kind: "return"; label: string; onReturn: () => void };

export function WorkspaceWindowHeader({
  place,
  title,
  titleHint,
  titleSlotRef,
  exit,
  onOpenInDock,
  onKeyDown,
  children,
}: {
  place: "page" | "settings";
  title: string;
  titleHint?: string;
  titleSlotRef?: Ref<HTMLDivElement>;
  exit: WorkspaceWindowExit;
  onOpenInDock?: () => void;
  onKeyDown?: KeyboardEventHandler<HTMLDivElement>;
  children?: ReactNode;
}) {
  const t = useT();
  return (
    <AgentSurfaceHeader place={place} {...closeSurfaceMarker("view")} onKeyDown={onKeyDown}>
      {exit.kind === "return" && <ReturnButton label={exit.label} onReturn={exit.onReturn} />}
      {titleSlotRef && (
        <div
          ref={titleSlotRef}
          data-slot="workspace-window-title-slot"
          {...stylex.props(styles.title, styles.titleSlot, typeStep.uiMd)}
        />
      )}
      <span
        data-window-title=""
        title={titleHint ?? title}
        {...stylex.props(styles.title, styles.defaultTitle, vocab.truncate, typeStep.uiMd)}
      >
        {title}
      </span>
      <div {...stylex.props(styles.actions)}>
        {children}
        {onOpenInDock && (
          <Tooltip>
            <Button
              aria-label={t("workspace.view.openBeside")}
              onClick={onOpenInDock}
              variant="ghost"
              isIconOnly
              size="sm"
            >
              <Icon glyph={iconGlyph("columns")} />
            </Button>
            <Tooltip.Content>{t("workspace.view.openBeside")}</Tooltip.Content>
          </Tooltip>
        )}
        {exit.kind === "close" && (
          <Tooltip>
            <Button
              aria-label={t("common.close")}
              onClick={exit.onClose}
              variant="ghost"
              isIconOnly
              size="sm"
            >
              <Icon glyph={iconGlyph("x")} />
            </Button>
            <Tooltip.Content>{t("common.close")}</Tooltip.Content>
          </Tooltip>
        )}
      </div>
    </AgentSurfaceHeader>
  );
}
