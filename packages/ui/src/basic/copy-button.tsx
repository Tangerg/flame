import * as stylex from "@stylexjs/stylex";
import { Check, Copy } from "@flame/icons/react";
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { Announcement } from "./announcement";
import { Button } from "./button";
import { useCopy } from "../clipboard";
import { Icon, type IconGlyph } from "./font-scale";
import type { OverlayPlacement } from "./overlay-placement";
import { color, motion } from "../tokens.stylex";
import { Tooltip } from "./tooltip";

const styles = stylex.create({
  leading: {
    position: "relative",
    display: "inline-flex",
    alignItems: "center",
    justifyContent: "center",
    width: "1rem",
    height: "1rem",
    flexShrink: 0,
  },
  glyph: {
    position: "absolute",
    transitionProperty: "opacity, transform",
    transitionDuration: motion.fast,
    transitionTimingFunction: motion.easeOut,
  },
  hidden: { opacity: 0, transform: "scale(0.8)" },
  check: { color: color.successSoftForeground },
});

export function CopyButton({
  material,
  label,
  copiedLabel,
  icon = Copy,
  showLabel = false,
  placement,
  write,
}: {
  /** Text that is still being written is read when it is copied. */
  material: string | (() => string);
  label: string;
  copiedLabel: string;
  icon?: IconGlyph;
  showLabel?: boolean;
  placement?: OverlayPlacement;
  write?: (material: string) => Promise<boolean>;
}) {
  const copy = useCopy(material, label, write, "inline");
  const subject = typeof material === "string" ? material : undefined;
  const [feedback, setFeedback] = useState<
    "pending" | { subject: string | undefined } | null
  >(null);
  const pending = feedback === "pending";
  const copied = feedback !== null && !pending && feedback.subject === subject;

  useEffect(() => {
    if (!feedback || feedback === "pending") return;
    const timer = window.setTimeout(() => setFeedback(null), 1500);
    return () => window.clearTimeout(timer);
  }, [feedback]);

  // A text that is being written changes in every frame, its button does not.
  const latest = useRef({ copy, subject });
  useLayoutEffect(() => {
    latest.current = { copy, subject };
  });

  async function handleCopy() {
    const { copy, subject } = latest.current;
    setFeedback("pending");
    setFeedback((await copy()) ? { subject } : null);
  }

  const size = showLabel ? "sm" : "md";
  const glyphs = (
    <>
      <Icon
        glyph={icon}
        size={size}
        {...stylex.props(styles.glyph, copied && styles.hidden)}
      />
      <Icon
        glyph={Check}
        size={size}
        {...stylex.props(styles.glyph, styles.check, !copied && styles.hidden)}
      />
    </>
  );
  return (
    <>
      {showLabel ? (
        <Button
          onClick={handleCopy}
          isPending={pending}
          variant="ghost"
          size="sm"
        >
          {!pending && <span {...stylex.props(styles.leading)}>{glyphs}</span>}
          {label}
        </Button>
      ) : (
        <Tooltip.Button
          placement={placement}
          hint={copied ? copiedLabel : label}
          aria-label={label}
          onClick={handleCopy}
          isPending={pending}
          variant="ghost"
          isIconOnly
          size="sm"
        >
          {glyphs}
        </Tooltip.Button>
      )}
      <Announcement>{copied && copiedLabel}</Announcement>
    </>
  );
}
