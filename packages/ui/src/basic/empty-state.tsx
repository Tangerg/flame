import * as stylex from "@stylexjs/stylex";
import type { CSSProperties, ReactNode } from "react";
import { color, leading, layout, space, type, weight } from "../tokens.stylex";
import { bequeathFocus } from "./record-focus";
import { Icon, type IconGlyph } from "./font-scale";
import { IconMark } from "./icon-mark";
import type { Tone } from "../tone";
import { toneInk } from "../tone-ink";
import { vocab } from "../vocabulary";

export type EmptyStateSize = "compact" | "comfortable";
export type EmptyStateAlign = "center" | "start";

const styles = stylex.create({
  root: {
    display: "flex",
    flexDirection: "column",
    alignItems: "center",
    justifyContent: "center",
    textAlign: "center",
    color: color.foregroundFaint,
    minWidth: 0,
  },
  rootCompact: {
    gap: layout.labelGap,
    paddingInline: layout.compactGutter,
    paddingBlock: layout.sectionGap,
  },
  rootComfortable: {
    gap: space.s2_5,
    paddingInline: layout.cardPadding,
    paddingBlock: space.s12,
  },
  inline: {
    display: "flex",
    alignItems: "flex-start",
    gap: space.s2,
    paddingBlock: layout.rowPadding,
    textAlign: "start",
    color: color.foregroundFaint,
    minWidth: 0,
  },
  inlineCopy: {
    display: "flex",
    flexDirection: "column",
    alignItems: "flex-start",
    gap: layout.labelGap,
    flex: 1,
    minWidth: 0,
  },
  title: {
    fontWeight: weight.medium,
    letterSpacing: "normal",
    color: color.foreground,
    overflowWrap: "anywhere",
    textWrap: "balance",
  },
  sub: {
    lineHeight: leading.body,
    color: color.muted,
    overflowWrap: "break-word",
  },
  centeredSub: { maxWidth: "min(100%,27em)", textWrap: "balance" },
  action: {
    display: "flex",
    flexWrap: "wrap",
    gap: layout.controlGap,
    marginTop: layout.labelGap,
  },
  centeredAction: { justifyContent: "center" },
});

const ROOT = {
  compact: styles.rootCompact,
  comfortable: styles.rootComfortable,
} as const;
const TITLE_TYPE = { compact: type.uiXs, comfortable: type.uiMd } as const;
// A note never reads larger than the title it explains.
const SUB_TYPE = { compact: type.uiXs, comfortable: type.uiSm } as const;
const GLYPH_SIZE = { compact: "xs", comfortable: "sm" } as const;

export function EmptyState({
  icon,
  title,
  sub,
  action,
  size = "comfortable",
  align = "center",
  style,
  tone,
}: {
  icon?: IconGlyph;
  title: string;
  sub?: ReactNode;
  action?: ReactNode;
  size?: EmptyStateSize;
  align?: EmptyStateAlign;
  style?: CSSProperties;
  tone?: Tone;
}) {
  const centered = align === "center";
  const copy = (
    <>
      {/* Preserve word boundaries when a containing control includes this feedback in its name. */}
      <div {...stylex.props(TITLE_TYPE[size], styles.title)}>{title} </div>
      {sub && (
        <div
          {...stylex.props(
            SUB_TYPE[size],
            vocab.sentence,
            styles.sub,
            centered && styles.centeredSub,
          )}
        >
          {sub}{" "}
        </div>
      )}
      {action && (
        <div
          {...stylex.props(styles.action, centered && styles.centeredAction)}
        >
          {action}
        </div>
      )}
    </>
  );
  if (!centered) {
    return (
      <div ref={bequeathFocus} {...stylex.props(styles.inline)} style={style}>
        {icon && (
          // Shares the title's type step so its 1lh box centres the glyph on the title line.
          <span
            {...stylex.props(
              TITLE_TYPE[size],
              vocab.firstLine,
              vocab.hold,
              tone && toneInk[tone],
            )}
          >
            <Icon glyph={icon} size={GLYPH_SIZE[size]} />
          </span>
        )}
        <div {...stylex.props(styles.inlineCopy)}>{copy}</div>
      </div>
    );
  }
  return (
    <div
      ref={bequeathFocus}
      {...stylex.props(styles.root, ROOT[size])}
      style={style}
    >
      {icon && (
        <IconMark
          size={size === "compact" ? "sm" : "lg"}
          tone={tone ?? "default"}
        >
          <Icon glyph={icon} size={size === "compact" ? "md" : "lg"} />
        </IconMark>
      )}
      {copy}
    </div>
  );
}
