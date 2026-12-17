import * as stylex from "@stylexjs/stylex";
import { type KeyboardEventHandler, type ReactNode, type Ref } from "react";
import { vocab, Button, Tooltip, Icon } from "@flame/ui";
import { space, type as typeStep, weight } from "@flame/ui/tokens.stylex";
import { useT } from "@/lib/i18n/index";
import { iconGlyph } from "@/ui/icons/index";
import { AgentSurfaceHeader } from "@/ui/agent/index";
import { ReturnButton } from "@/features/shell/workbench/panel/ReturnButton";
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
      ":is([data-slot='workspace-window-title-slot']:not(:empty) + *)": "none",
    },
  },
  actions: { display: "flex", alignItems: "center", flexShrink: 0, gap: space.s0_5 },
});

type WorkspaceWindowExit =
  { kind: "close"; onClose: () => void } | { kind: "return"; label: string; onReturn: () => void };

export function WorkspaceWindowHeader({
  title,
  titleHint,
  titleSlotRef,
  exit,
  onOpenInDock,
  onKeyDown,
  children,
}: {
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
    <AgentSurfaceHeader
      corner="window"
      data-slot="workspace-window-header"
      data-workbench-close="view"
      onKeyDown={onKeyDown}
    >
      {exit.kind === "return" && <ReturnButton label={exit.label} onReturn={exit.onReturn} />}
      {titleSlotRef && (
        <div
          ref={titleSlotRef}
          data-slot="workspace-window-title-slot"
          {...stylex.props(styles.title, styles.titleSlot, typeStep.uiMd)}
        />
      )}
      <span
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
              <Icon glyph={iconGlyph("columns")} size="md" />
            </Button>
            <Tooltip.Content>{t("workspace.view.openBeside")}</Tooltip.Content>
          </Tooltip>
        )}
        {exit.kind === "close" && (
          <Tooltip>
            <Button
              aria-label={t("common.close")}
              data-chrome-focus=""
              onClick={exit.onClose}
              variant="ghost"
              isIconOnly
              size="sm"
            >
              <Icon glyph={iconGlyph("x")} size="sm" />
            </Button>
            <Tooltip.Content>{t("common.close")}</Tooltip.Content>
          </Tooltip>
        )}
      </div>
    </AgentSurfaceHeader>
  );
}
