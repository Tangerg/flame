import * as stylex from "@stylexjs/stylex";
import type { ReactElement } from "react";
import { Popover, ScrollRegion, vocab } from "@flame/ui";
import { color, face, leading, space, type as typeStep } from "@flame/ui/tokens.stylex";

const styles = stylex.create({
  card: {
    display: "flex",
    flexDirection: "column",
    width: "max-content",
    maxWidth: "min(24rem, var(--available-width))",
    maxHeight: "min(16rem, var(--available-height))",
    overflow: "hidden",
  },
  codeCard: { maxWidth: "min(36rem, var(--available-width))" },
  origin: {
    flexShrink: 0,
    paddingBlockStart: space.s3,
    paddingInline: space.s4,
    color: color.muted,
  },
  text: {
    paddingBlock: space.s3,
    paddingInline: space.s4,
    color: color.foregroundSoft,
    lineHeight: leading.body,
    whiteSpace: "pre-wrap",
    overflowWrap: "anywhere",
  },
  code: { whiteSpace: "pre", overflowWrap: "normal", lineHeight: leading.relaxed },
  underOrigin: { paddingBlockStart: space.s1_5 },
});

/** Shows attached text while the pointer rests on its trigger. Without another meaning, a press keeps it open. */
export function AttachedText({
  label,
  origin,
  text,
  code,
  onPress,
  children,
}: {
  label: string;
  origin?: string;
  text: string;
  code?: boolean;
  onPress?: (trigger: HTMLElement) => void;
  children: ReactElement;
}) {
  return (
    <Popover openOnHover onPress={onPress}>
      {children}
      <Popover.Content
        placement="top start"
        aria-label={label}
        {...stylex.props(styles.card, code && styles.codeCard)}
      >
        {origin && (
          <div {...stylex.props(styles.origin, typeStep.uiXs, vocab.truncate)}>
            <bdi>{origin}</bdi>
          </div>
        )}
        <ScrollRegion
          label={label}
          data-copyable=""
          styles={[
            styles.text,
            code ? [styles.code, face.mono, typeStep.code] : typeStep.uiSm,
            !!origin && styles.underOrigin,
          ]}
        >
          {text}
        </ScrollRegion>
      </Popover.Content>
    </Popover>
  );
}
