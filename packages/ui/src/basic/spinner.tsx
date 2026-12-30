import * as stylex from "@stylexjs/stylex";
import { useId, type ComponentPropsWithRef } from "react";
import { clsx } from "clsx";
import { motion } from "../tokens.stylex";

const spin = stylex.keyframes({ to: { transform: "rotate(360deg)" } });
const appear = stylex.keyframes({ from: { opacity: 0 } });

const styles = stylex.create({
  root: {
    "@layer components": {
      display: "inline-flex",
      flexShrink: 0,
      pointerEvents: "none",
      animationName: spin,
      animationDuration: "calc(750ms * var(--motion-scale))",
      animationTimingFunction: "linear",
      animationIterationCount: "infinite",
    },
  },
  delayed: {
    animationName: appear,
    animationDuration: motion.med,
    animationDelay: "250ms",
    animationFillMode: "backwards",
  },
});
const sizes = stylex.create({
  xs: {
    "@layer components": { width: "var(--icon-xs)", height: "var(--icon-xs)" },
  },
  sm: {
    "@layer components": { width: "var(--icon-sm)", height: "var(--icon-sm)" },
  },
  md: {
    "@layer components": { width: "var(--icon-md)", height: "var(--icon-md)" },
  },
});

export interface SpinnerProps extends ComponentPropsWithRef<"span"> {
  /** That of the icon it stands in for. */
  size?: keyof typeof sizes;
  /** Out of sight at first: most work ends sooner than a spinner can be read. */
  isDelayed?: boolean;
}

/**
 * It takes the color of the text around it. Without a label it is decorative: the busy
 * control or region around it carries the status.
 */
export function Spinner({
  className,
  isDelayed,
  size = "md",
  ...props
}: SpinnerProps) {
  const id = useId();
  const labeled =
    props["aria-label"] != null || props["aria-labelledby"] != null;
  return (
    <span
      role={labeled ? "status" : undefined}
      aria-hidden={labeled ? undefined : true}
      data-slot="spinner"
      {...props}
      className={clsx(
        stylex.props(styles.root, sizes[size]).className,
        className,
      )}
    >
      <svg
        aria-hidden
        viewBox="0 0 24 24"
        {...stylex.props(isDelayed && styles.delayed)}
      >
        <defs>
          <linearGradient
            id={`${id}-head`}
            x1="50%"
            x2="50%"
            y1="5.271%"
            y2="91.793%"
          >
            <stop offset="0%" stopColor="currentColor" />
            <stop offset="100%" stopColor="currentColor" stopOpacity={0.55} />
          </linearGradient>
          <linearGradient
            id={`${id}-tail`}
            x1="50%"
            x2="50%"
            y1="15.24%"
            y2="87.15%"
          >
            <stop offset="0%" stopColor="currentColor" stopOpacity={0} />
            <stop offset="100%" stopColor="currentColor" stopOpacity={0.55} />
          </linearGradient>
        </defs>
        <g fill="none">
          <path
            d="M8.749.021a1.5 1.5 0 0 1 .497 2.958A7.5 7.5 0 0 0 3 10.375a7.5 7.5 0 0 0 7.5 7.5v3c-5.799 0-10.5-4.7-10.5-10.5C0 5.23 3.726.865 8.749.021"
            fill={`url(#${id}-head)`}
            transform="translate(1.5 1.625)"
          />
          <path
            d="M15.392 2.673a1.5 1.5 0 0 1 2.119-.115A10.48 10.48 0 0 1 21 10.375c0 5.8-4.701 10.5-10.5 10.5v-3a7.5 7.5 0 0 0 5.007-13.084a1.5 1.5 0 0 1-.115-2.118"
            fill={`url(#${id}-tail)`}
            transform="translate(1.5 1.625)"
          />
        </g>
      </svg>
    </span>
  );
}
