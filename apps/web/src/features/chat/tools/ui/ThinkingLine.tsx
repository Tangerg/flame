import * as stylex from "@stylexjs/stylex";
import { ActivityLine, useContentVisible } from "@flame/ui";
import { motion } from "@flame/ui/tokens.stylex";
import { useRuntimeAway } from "@/features/connection/public/serviceStatus";
import { useT } from "@/lib/i18n";
import { iconGlyph } from "@/ui/icons/index";
import { Elapsed } from "@/ui/index";

const appear = stylex.keyframes({ from: { opacity: 0 } });
const styles = stylex.create({
  line: {
    pointerEvents: "none",
    animationName: appear,
    animationDuration: motion.med,
    animationTimingFunction: motion.easeOut,
    animationFillMode: "backwards",
  },
  after: (delay: string) => ({ animationDelay: delay }),
});

/** Keeps the place of what comes next, and says that the model is at it. */
export function ThinkingLine({
  since,
  delay = "var(--dur-med)",
}: {
  since?: number;
  delay?: string;
}) {
  const t = useT();
  const visible = useContentVisible();
  // Out of reach, nobody can tell what the model is doing.
  const away = useRuntimeAway();
  if (!visible || away) return null;
  return (
    <div data-markdown-copy="exclude" {...stylex.props(styles.line, styles.after(delay))}>
      <ActivityLine
        active
        icon={iconGlyph("brain")}
        label={t("message.thinking")}
        status={since !== undefined && <Elapsed since={since} />}
      />
    </div>
  );
}
