import * as stylex from "@stylexjs/stylex";
import { Check, Copy } from "@flame/icons/react";
import { useEffect, useState } from "react";
import { Button } from "./button";
import { useCopy } from "./clipboard";
import { Icon } from "./font-scale";
import type { Placement } from "./overlay-placement";
import { color, motion } from "./tokens.stylex";
import { Tooltip } from "./tooltip";

const styles = stylex.create({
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
  copiedLabel = "Copied",
  placement,
  write,
  ...props
}: {
  material: string;
  label: string;
  copiedLabel?: string;
  placement?: Placement;
  write?: (material: string) => Promise<boolean>;
  className?: string;
}) {
  const copy = useCopy(material, label, write, "inline");
  const [feedback, setFeedback] = useState<
    "pending" | { material: string } | null
  >(null);
  const pending = feedback === "pending";
  const copied = !pending && feedback?.material === material;

  useEffect(() => {
    if (!feedback || feedback === "pending") return;
    const timer = window.setTimeout(() => setFeedback(null), 1500);
    return () => window.clearTimeout(timer);
  }, [feedback]);

  async function handleCopy() {
    setFeedback("pending");
    setFeedback((await copy()) ? { material } : null);
  }

  return (
    <>
      <Tooltip>
        <Button
          {...props}
          aria-label={label}
          onClick={handleCopy}
          isPending={pending}
          variant="ghost"
          isIconOnly
          size="sm"
        >
          <Icon
            glyph={Copy}
            {...stylex.props(styles.glyph, copied && styles.hidden)}
          />
          <Icon
            glyph={Check}
            {...stylex.props(
              styles.glyph,
              styles.check,
              !copied && styles.hidden,
            )}
          />
        </Button>
        <Tooltip.Content placement={placement}>
          {copied ? copiedLabel : label}
        </Tooltip.Content>
      </Tooltip>
      <span className="sr-only" role="status">
        {copied && copiedLabel}
      </span>
    </>
  );
}
