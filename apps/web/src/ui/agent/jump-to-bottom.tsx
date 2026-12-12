import * as stylex from "@stylexjs/stylex";
import { type Ref } from "react";
import { Button, Tooltip, Icon } from "@flame/ui";
import { corner, layout, space } from "@flame/ui/tokens.stylex";
import { useT } from "@/lib/i18n/index";
import { iconGlyph } from "@/ui/icons/index";
type JumpDockPlacement = "above-composer" | "reader-footer";
const styles = stylex.create({
  dock: { pointerEvents: "none" },
  aboveComposer: {
    position: "absolute",
    left: "50%",
    translate: "-50% 0",
    zIndex: 3,
    bottom: "calc(100% + var(--transcript-jump-gap))",
  },
  readerFooter: {
    display: "flex",
    justifyContent: "center",
    alignItems: "center",
    flexShrink: 0,
    paddingBlockStart: layout.controlGap,
    paddingBlockEnd: "var(--transcript-jump-gap)",
  },
  shown: { translate: "0 0", opacity: 1, pointerEvents: "auto" },
  hidden: { translate: `0 ${space.s1}`, opacity: 0, pointerEvents: "none" },
});

export function AgentJumpToBottom({
  visible,
  onClick,
  placement,
  dockRef,
}: {
  visible: boolean;
  onClick: () => void;
  placement: JumpDockPlacement;
  dockRef?: Ref<HTMLDivElement>;
}) {
  const t = useT();
  const label = t("chat.jumpToBottom");
  const aboveComposer = placement === "above-composer";
  return (
    <div
      ref={dockRef}
      data-slot={aboveComposer ? "composer-jump" : undefined}
      hidden={aboveComposer && !visible}
      {...stylex.props(styles.dock, aboveComposer ? styles.aboveComposer : styles.readerFooter)}
    >
      <Tooltip>
        <Button
          type="button"
          aria-label={label}
          aria-hidden={!visible}
          onClick={onClick}
          tabIndex={visible ? 0 : -1}
          {...stylex.props(corner.pill, visible ? styles.shown : styles.hidden)}
          variant="tertiary"
          isIconOnly
          size="md"
        >
          <Icon glyph={iconGlyph("chevron-down")} size="md" />
        </Button>
        <Tooltip.Content>{label}</Tooltip.Content>
      </Tooltip>
    </div>
  );
}
