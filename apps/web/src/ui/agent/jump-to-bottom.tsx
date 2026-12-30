import * as stylex from "@stylexjs/stylex";
import type { Ref } from "react";
import { LatestButton, type ReadingState } from "@flame/ui";
import { layout } from "@flame/ui/tokens.stylex";
import { useT } from "@/lib/i18n/index";
import { focusedDraft } from "./draft-focus";

type JumpDockPlacement = "above-composer" | "reader-footer";

const styles = stylex.create({
  dock: { pointerEvents: "none" },
  aboveComposer: {
    "--latest-shadow": "var(--surface-shadow), 0 0 6px 3px var(--app-content-surface)",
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
  const aboveComposer = placement === "above-composer";
  return (
    <div
      ref={dockRef}
      data-slot={aboveComposer ? "composer-jump" : undefined}
      {...stylex.props(styles.dock, aboveComposer ? styles.aboveComposer : styles.readerFooter)}
    >
      <LatestButton
        inline
        reader={reader}
        label={t("chat.jumpToBottom")}
        preserveFocus={(trigger) => !!focusedDraft(trigger)}
      />
    </div>
  );
}
