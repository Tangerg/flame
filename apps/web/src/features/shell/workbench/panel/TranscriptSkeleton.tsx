import * as stylex from "@stylexjs/stylex";
import { Skeleton, SkeletonGroup } from "@flame/ui";
import { corner, leading, radius, space, type } from "@flame/ui/tokens.stylex";
import { readingColumn } from "@/features/chat/public/message/rendering";
import { useT } from "@/lib/i18n/index";

const styles = stylex.create({
  turn: {
    display: "flex",
    flexDirection: "column",
    gap: "calc(1lh - 0.65em)",
    paddingBlockStart: space.s4,
    lineHeight: leading.prose,
  },
  prompt: {
    alignSelf: "flex-end",
    width: "40%",
    height: `calc(1lh + 2 * ${space.s2_5})`,
    marginBlockEnd: space.s4,
  },
  line: { height: "0.65em", borderRadius: radius.xs },
});

/** Holds the place of a saved conversation until its first snapshot arrives. */
export function TranscriptSkeleton() {
  const t = useT();
  return (
    <div className="msg-scroll-viewport">
      <SkeletonGroup
        label={t("common.loading")}
        {...stylex.props(
          readingColumn.box,
          readingColumn.gutter,
          readingColumn.messageTextStart,
          type.prose,
          styles.turn,
        )}
      >
        <Skeleton {...stylex.props(styles.prompt, corner.bubble)} />
        {["96%", "88%", "93%", "54%"].map((width) => (
          <Skeleton key={width} {...stylex.props(styles.line)} style={{ width }} />
        ))}
      </SkeletonGroup>
    </div>
  );
}
