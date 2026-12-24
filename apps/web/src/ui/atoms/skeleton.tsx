import * as stylex from "@stylexjs/stylex";
import { motion, radius, space, surface } from "@flame/ui/tokens.stylex";
const appear = stylex.keyframes({ from: { opacity: 0 } });

const styles = stylex.create({
  // Content that arrives at once should not be announced by a flash of placeholders.
  delayed: {
    animationName: appear,
    animationDuration: motion.med,
    animationDelay: "200ms",
    animationFillMode: "backwards",
  },
  line: {
    position: "relative",
    display: "inline-block",
    overflow: "hidden",
    borderRadius: radius.xs,
    backgroundColor: surface.default,
  },
  sweep: {
    position: "absolute",
    inset: 0,
    backgroundImage:
      "linear-gradient(100deg, transparent 0%, var(--surface-secondary) 50%, transparent 100%)",
    animation: { default: motion.sweep, "@media (prefers-reduced-motion: reduce)": "none" },
  },
  rowStacked: { display: "flex", flexDirection: "column", gap: space.s1_5, paddingBlock: space.s2 },
  rowCompact: {
    display: "flex",
    height: "max(var(--density-row-height), var(--control-target-min))",
    alignItems: "center",
    gap: "var(--density-row-gap)",
    paddingInline: space.s2,
  },
  listStacked: {
    display: "flex",
    flexDirection: "column",
    gap: space.s2,
    paddingBlock: space.s2,
  },
  listCompact: { display: "flex", flexDirection: "column" },
  text: {
    display: "flex",
    flexDirection: "column",
    width: "32ch",
    maxWidth: "100%",
    gap: space.s2,
    paddingBlock: space.s1_5,
  },
});

function SkeletonLine({
  width = "100%",
  height = 10,
}: {
  width?: string;
  height?: number | string;
}) {
  return (
    <span {...stylex.props(styles.line)} style={{ width, height }}>
      <span aria-hidden {...stylex.props(styles.sweep)} />
    </span>
  );
}

export function SkeletonText({ label = "Loading…" }: { label?: string }) {
  return (
    <output {...stylex.props(styles.text, styles.delayed)} aria-busy="true" aria-live="polite">
      <span className="sr-only">{label}</span>
      <SkeletonLine height="0.65em" />
      <SkeletonLine width="88%" height="0.65em" />
      <SkeletonLine width="62%" height="0.65em" />
    </output>
  );
}

// Uneven widths read as titles; equal bars read as a control.
const LABEL_WIDTHS = ["72%", "54%", "64%", "46%"] as const;

function SkeletonRow({ variant, index }: { variant: SkeletonListVariant; index: number }) {
  if (variant !== "stacked") {
    return (
      <div {...stylex.props(styles.rowCompact)}>
        {variant === "compact" && <SkeletonLine width="var(--icon-md)" height="var(--icon-md)" />}
        <SkeletonLine width={LABEL_WIDTHS[index % LABEL_WIDTHS.length]} height={8} />
      </div>
    );
  }
  return (
    <div {...stylex.props(styles.rowStacked)}>
      <SkeletonLine width="68%" />
      <SkeletonLine width="38%" height={8} />
    </div>
  );
}

/** `compact` stands in for icon rows and `label` for rows of text alone. */
export type SkeletonListVariant = "stacked" | "compact" | "label";

export function SkeletonList({
  count = 4,
  label = "Loading…",
  variant = "stacked",
}: {
  count?: number;
  label?: string | null;
  variant?: SkeletonListVariant;
}) {
  const announcesLoading = label !== null;
  const Container = announcesLoading ? "output" : "div";
  return (
    <Container
      {...stylex.props(
        variant === "stacked" ? styles.listStacked : styles.listCompact,
        styles.delayed,
      )}
      aria-busy="true"
      aria-live={announcesLoading ? "polite" : undefined}
    >
      {announcesLoading && <span className="sr-only">{label}</span>}
      {Array.from({ length: count }, (_, i) => (
        <SkeletonRow key={i} variant={variant} index={i} />
      ))}
    </Container>
  );
}
