import * as stylex from "@stylexjs/stylex";
import type { ComponentPropsWithRef, CSSProperties } from "react";
import { clsx } from "clsx";
import { useContentVisible } from "../content-visibility";
import { layout, radius, space, surface } from "../tokens.stylex";
import { vocab } from "../vocabulary";

const sweep = stylex.keyframes({
  to: { transform: "translateX(calc(var(--skeleton-direction) * 200%))" },
});

const styles = stylex.create({
  block: {
    "@layer components": {
      "--skeleton-direction": { default: 1, ":dir(rtl)": -1 },
      position: "relative",
      overflow: "hidden",
      pointerEvents: "none",
      borderRadius: radius.step2xs,
      backgroundColor: `color-mix(in oklab, ${surface.surfaceTertiary} 70%, transparent)`,
      "::after": {
        content: '""',
        position: "absolute",
        inset: 0,
        translate: "calc(var(--skeleton-direction) * -100%) 0",
        animationName: sweep,
        animationDuration: "calc(2s * var(--motion-scale))",
        animationTimingFunction: "linear",
        animationIterationCount: "infinite",
        backgroundImage: `linear-gradient(90deg, transparent, ${surface.surfaceTertiary}, transparent)`,
      },
    },
  },
  resting: {
    "@layer components": { "::after": { animationPlayState: "paused" } },
  },
  group: { position: "relative" },
  form: {
    display: "grid",
    gridTemplateColumns: "minmax(0,1fr)",
    minWidth: 0,
    maxWidth: "100%",
  },
  dialog: { gap: layout.sectionGap },
  field: {
    height: layout.labeledFieldHeight,
    gridTemplateRows: "1fr auto",
    gap: layout.labelGap,
  },
  fieldLabel: {
    height: "0.625rem",
    width: "min(45%,8rem)",
    alignSelf: "center",
    borderRadius: radius.xs,
  },
  control: { height: layout.controlHeight, borderRadius: radius.field },
  actions: {
    display: "flex",
    justifyContent: "flex-end",
    gap: layout.controlGap,
  },
  button: {
    height: layout.controlHeight,
    width: "3.75rem",
    borderRadius: radius.button,
  },
  text: {
    display: "flex",
    flexDirection: "column",
    gap: space.s2,
    width: "32ch",
    maxWidth: "100%",
    paddingBlock: space.s1_5,
  },
  textLine: { height: "0.65em", borderRadius: radius.xs },
  list: { display: "flex", flexDirection: "column" },
  stackedList: { gap: space.s2, paddingBlock: space.s2 },
  stackedRow: {
    display: "flex",
    flexDirection: "column",
    gap: space.s1_5,
    paddingBlock: space.s2,
  },
  row: {
    display: "flex",
    alignItems: "center",
    gap: "var(--density-row-gap)",
    height: "max(var(--density-row-height), var(--control-target-min))",
    paddingInline: space.s2,
  },
  icon: { flexShrink: 0, width: 16, height: 16, borderRadius: radius.xs },
  line: { height: 8, borderRadius: radius.xs },
  title: { height: 10 },
});

export type SkeletonProps = ComponentPropsWithRef<"div">;

export function Skeleton({ className, ...props }: SkeletonProps) {
  const isSeen = useContentVisible();
  return (
    <div
      aria-hidden="true"
      data-slot="skeleton"
      {...props}
      className={clsx(
        stylex.props(styles.block, !isSeen && styles.resting).className,
        className,
      )}
    />
  );
}

/** Holds the place of something being read. A quick read never shows it. */
export function SkeletonGroup({
  label,
  className,
  children,
  ...props
}: ComponentPropsWithRef<"div"> & { label: string }) {
  return (
    <div
      role="status"
      {...props}
      className={clsx(
        stylex.props(styles.group, vocab.appearLate).className,
        className,
      )}
    >
      <span className="sr-only">{label}</span>
      {children}
    </div>
  );
}

export function SkeletonForm({
  label,
  variant = "field",
  style,
}: {
  label: string;
  variant?: "field" | "dialog";
  style?: CSSProperties;
}) {
  const dialog = variant === "dialog";
  return (
    <SkeletonGroup
      label={label}
      style={style}
      {...stylex.props(styles.form, dialog ? styles.dialog : styles.field)}
    >
      {!dialog && <Skeleton {...stylex.props(styles.fieldLabel)} />}
      <Skeleton {...stylex.props(styles.control)} />
      {dialog && (
        <div {...stylex.props(styles.actions)}>
          <Skeleton {...stylex.props(styles.button)} />
          <Skeleton {...stylex.props(styles.button)} />
        </div>
      )}
    </SkeletonGroup>
  );
}

export function SkeletonText({ label }: { label: string }) {
  return (
    <SkeletonGroup label={label} {...stylex.props(styles.text)}>
      {["100%", "88%", "62%"].map((width) => (
        <Skeleton
          key={width}
          {...stylex.props(styles.textLine)}
          style={{ width }}
        />
      ))}
    </SkeletonGroup>
  );
}

// Uneven widths read as text; equal bars read as a control.
const WIDTHS = [
  { title: "72%", detail: "44%" },
  { title: "54%", detail: "36%" },
  { title: "64%", detail: "50%" },
  { title: "46%", detail: "32%" },
];

/**
 * Rows on their way: a title over a detail, an icon beside a title, or a title
 * alone.
 */
export function SkeletonList({
  label,
  count = 4,
  variant = "stacked",
}: {
  label: string;
  count?: number;
  variant?: "stacked" | "compact" | "label";
}) {
  const stacked = variant === "stacked";
  return (
    <SkeletonGroup
      label={label}
      {...stylex.props(styles.list, stacked && styles.stackedList)}
    >
      {Array.from({ length: count }, (_, index) => {
        const { title, detail } = WIDTHS[index % WIDTHS.length]!;
        return (
          <div
            key={index}
            {...stylex.props(stacked ? styles.stackedRow : styles.row)}
          >
            {variant === "compact" && (
              <Skeleton {...stylex.props(styles.icon)} />
            )}
            <Skeleton
              {...stylex.props(styles.line, stacked && styles.title)}
              style={{ width: title }}
            />
            {stacked && (
              <Skeleton
                {...stylex.props(styles.line)}
                style={{ width: detail }}
              />
            )}
          </div>
        );
      })}
    </SkeletonGroup>
  );
}
