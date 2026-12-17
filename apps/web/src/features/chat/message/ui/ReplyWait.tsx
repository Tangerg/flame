import * as stylex from "@stylexjs/stylex";
import { useContentVisible } from "@flame/ui";
import { color, space, type } from "@flame/ui/tokens.stylex";
import { motion } from "motion/react";
import { useEffect, useState } from "react";
import { useMotion } from "@/lib/motion";
import { useT } from "@/lib/i18n";
import { Icon, Loader } from "@/ui/index";
import { activityLine } from "@/ui/agent/index";

const styles = stylex.create({
  wait: {
    display: "flex",
    alignItems: "center",
    gap: space.s2,
    color: color.muted,
    marginBlockStart: space.s4,
    pointerEvents: "none",
  },
});

export function ReplyWait({ waiting }: { waiting: boolean }) {
  const t = useT();
  const visible = useContentVisible();
  const { disclosureTransition } = useMotion();
  const [ready, setReady] = useState(false);
  useEffect(() => {
    if (!waiting || !visible) {
      setReady(false);
      return;
    }
    const timer = window.setTimeout(() => setReady(true), 300);
    return () => window.clearTimeout(timer);
  }, [waiting, visible]);
  // The first assistant row takes the same place. An exit would paint both labels.
  if (!visible || !waiting || !ready) return null;
  return (
    <motion.div
      role="status"
      data-markdown-copy="exclude"
      initial={{ opacity: 0 }}
      animate={{ opacity: 1 }}
      transition={disclosureTransition}
      {...stylex.props(styles.wait, activityLine.row, type.uiMd)}
    >
      <Icon name="brain" size="md" />
      <Loader text={t("reasoning.thinking")} />
    </motion.div>
  );
}
