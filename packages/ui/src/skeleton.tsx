import type { ComponentPropsWithRef, CSSProperties } from "react";
import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import { skeleton } from "./skeleton.styles";

export type SkeletonProps = ComponentPropsWithRef<"div">;

export function Skeleton({ className, ...props }: SkeletonProps) {
  return (
    <div
      aria-hidden="true"
      data-slot="skeleton"
      {...props}
      className={clsx(stylex.props(skeleton.block).className, className)}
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
      className={clsx(stylex.props(skeleton.group).className, className)}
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
      {...stylex.props(
        skeleton.form,
        dialog ? skeleton.dialog : skeleton.field,
      )}
    >
      {!dialog && <Skeleton {...stylex.props(skeleton.fieldLabel)} />}
      <Skeleton {...stylex.props(skeleton.control)} />
      {dialog && (
        <div {...stylex.props(skeleton.actions)}>
          <Skeleton {...stylex.props(skeleton.button)} />
          <Skeleton {...stylex.props(skeleton.button)} />
        </div>
      )}
    </SkeletonGroup>
  );
}

export function SkeletonText({ label }: { label: string }) {
  return (
    <SkeletonGroup label={label} {...stylex.props(skeleton.text)}>
      {["100%", "88%", "62%"].map((width) => (
        <Skeleton
          key={width}
          {...stylex.props(skeleton.textLine)}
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
      {...stylex.props(skeleton.list, stacked && skeleton.stackedList)}
    >
      {Array.from({ length: count }, (_, index) => {
        const { title, detail } = WIDTHS[index % WIDTHS.length]!;
        return (
          <div
            key={index}
            {...stylex.props(stacked ? skeleton.stackedRow : skeleton.row)}
          >
            {variant === "compact" && (
              <Skeleton {...stylex.props(skeleton.icon)} />
            )}
            <Skeleton
              {...stylex.props(skeleton.line, stacked && skeleton.title)}
              style={{ width: title }}
            />
            {stacked && (
              <Skeleton
                {...stylex.props(skeleton.line)}
                style={{ width: detail }}
              />
            )}
          </div>
        );
      })}
    </SkeletonGroup>
  );
}
