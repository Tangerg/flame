import * as stylex from "@stylexjs/stylex";
import { ActivityLine, useContentVisible } from "@flame/ui";
import { motion } from "motion/react";
import { useRuntimeAway } from "@/features/connection/public/serviceStatus";
import { useMotion } from "@/lib/motion";
import { useT } from "@/lib/i18n";
import { iconGlyph } from "@/ui/icons/index";
import { Elapsed } from "@/ui/index";

const styles = stylex.create({ line: { pointerEvents: "none" } });

/** Keeps the place of what comes next, and says that the model is at it. */
export function ThinkingLine({ since, delay }: { since?: number; delay?: number }) {
  const t = useT();
  const visible = useContentVisible();
  // Out of reach, nobody can tell what the model is doing.
  const away = useRuntimeAway();
  const { disclosureTransition } = useMotion();
  if (!visible || away) return null;
  return (
    <motion.div
      data-markdown-copy="exclude"
      initial={{ opacity: 0 }}
      animate={{ opacity: 1 }}
      transition={{ ...disclosureTransition, delay: delay ?? disclosureTransition.duration }}
      {...stylex.props(styles.line)}
    >
      <ActivityLine
        active
        icon={iconGlyph("brain")}
        label={t("message.thinking")}
        status={since !== undefined && <Elapsed since={since} />}
      />
    </motion.div>
  );
}
