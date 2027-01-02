import * as stylex from "@stylexjs/stylex";
import type { Ref } from "react";
import { LatestButton, type ReadingState } from "@flame/ui";
import { layout, space } from "@flame/ui/tokens.stylex";
import { useT } from "@/lib/i18n/index";
import { focusedDraft } from "./draft-focus";
import { conversationEnd } from "./shell.stylex";

type JumpDockPlacement = "above-composer" | "reader-footer";

const styles = stylex.create({
  dock: { pointerEvents: "none" },
  aboveComposer: {
    position: "absolute",
    left: "50%",
    translate: "-50% 0",
    zIndex: 3,
    bottom: `calc(100% + ${conversationEnd.jumpGap})`,
  },
  readerFooter: {
    display: "flex",
    justifyContent: "center",
    alignItems: "center",
    flexShrink: 0,
    paddingBlockStart: layout.controlGap,
    paddingBlockEnd: space.s4,
  },
});

export function AgentJumpToBottom({
  reader,
  placement,
  dockRef,
}: {
  reader: ReadingState | null;
  placement: JumpDockPlacement;
  dockRef?: Ref<HTMLDivElement>;
}) {
  const t = useT();
  const place = placement === "above-composer" ? styles.aboveComposer : styles.readerFooter;
  return (
    <div ref={dockRef} {...stylex.props(styles.dock, place)}>
      <LatestButton
        inline
        reader={reader}
        label={t("chat.jumpToBottom")}
        preserveFocus={(trigger) => !!focusedDraft(trigger)}
      />
    </div>
  );
}
