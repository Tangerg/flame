import * as stylex from "@stylexjs/stylex";
import { useContentVisible } from "@flame/ui";
import { color, space, type } from "@flame/ui/tokens.stylex";
import { motion } from "motion/react";
import { useRuntimeAway } from "@/features/connection/public/serviceStatus";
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
    pointerEvents: "none",
  },
});

export function ReplyWait({
  waiting,
  styles: placement,
}: {
  waiting: boolean;
  styles?: stylex.StyleXStyles;
}) {
  // The first assistant row takes the same place. An exit would paint both labels.
  return waiting ? <Waiting styles={placement} /> : null;
}

function Waiting({ styles: placement }: { styles?: stylex.StyleXStyles }) {
  const t = useT();
  const visible = useContentVisible();
  // Out of reach, nobody can tell what the model is doing.
  const away = useRuntimeAway();
  const { disclosureTransition } = useMotion();
  if (!visible || away) return null;
  return (
    <motion.div
      role="status"
      data-markdown-copy="exclude"
      initial={{ opacity: 0 }}
      animate={{ opacity: 1 }}
      transition={{ ...disclosureTransition, delay: disclosureTransition.duration }}
      {...stylex.props(styles.wait, activityLine.row, type.uiMd, placement)}
    >
      <Icon name="brain" size="md" />
      <Loader text={t("reasoning.thinking")} />
    </motion.div>
  );
}
