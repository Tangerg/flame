import * as stylex from "@stylexjs/stylex";
import { formatClock, formatDay } from "../date-time";
import { Icon, type IconGlyph } from "./font-scale";
import { color, leading, space, type, weight } from "../tokens.stylex";
import { RecordTime } from "./record-time";
import { vocab } from "../vocabulary";

export interface NavRowPreview {
  time?: { value: string; locale: string };
  facts: readonly {
    icon?: IconGlyph;
    value?: string;
    dir?: "ltr" | "rtl" | "auto";
  }[];
}

const styles = stylex.create({
  card: {
    display: "grid",
    maxInlineSize: "100%",
    gap: space.s1,
    lineHeight: leading.body,
  },
  titled: {
    inlineSize: "calc(var(--spacing) * 64)",
    paddingBlock: space.s0_5,
  },
  heading: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "baseline",
    columnGap: space.s2,
    rowGap: space.s0_5,
  },
  title: {
    display: "-webkit-box",
    flex: "1 1 10ch",
    minInlineSize: 0,
    overflow: "hidden",
    fontWeight: weight.medium,
    WebkitBoxOrient: "vertical",
    WebkitLineClamp: 3,
  },
  time: { color: color.foregroundFaint, wordBreak: "keep-all" },
  fact: { display: "flex", alignItems: "flex-start", gap: space.s1_5 },
  secondary: { color: color.muted },
  text: { minInlineSize: 0, overflowWrap: "anywhere", whiteSpace: "pre-wrap" },
});

export function navDescription({ time, facts }: NavRowPreview, today: number) {
  const values = facts.map((fact) => fact.value);
  if (time) {
    const { locale, value } = time;
    values.push(
      `${formatDay(locale, value, today)} ${formatClock(locale, value)}`.trim(),
    );
  }
  return values.filter(Boolean).join(" — ");
}

export function NavPreview({
  title,
  preview: { time, facts },
}: {
  title?: string;
  preview: NavRowPreview;
}) {
  return (
    <span
      aria-hidden="true"
      {...stylex.props(styles.card, !!title && styles.titled)}
    >
      {(title || time?.value) && (
        <span {...stylex.props(styles.heading)}>
          {title && (
            <bdi {...stylex.props(styles.title, type.uiSm)}>{title}</bdi>
          )}
          {time?.value && (
            <span {...stylex.props(styles.time, type.uiXs)}>
              <RecordTime
                at={time.value}
                locale={time.locale}
                variant="relative"
              />
            </span>
          )}
        </span>
      )}
      {facts.map(
        ({ icon, value, dir }, i) =>
          value && (
            <span
              key={i}
              {...stylex.props(
                styles.fact,
                !!title && styles.secondary,
                type.uiXs,
              )}
            >
              {icon && (
                <span {...stylex.props(vocab.firstLine)}>
                  <Icon glyph={icon} size="xs" />
                </span>
              )}
              <bdi dir={dir} {...stylex.props(styles.text)}>
                {value}
              </bdi>
            </span>
          ),
      )}
    </span>
  );
}
