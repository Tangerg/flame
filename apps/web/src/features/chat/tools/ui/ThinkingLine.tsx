import * as stylex from "@stylexjs/stylex";
import { ActivityLine, useContentVisible, vocab } from "@flame/ui";
import { useRuntimeAway } from "@/features/connection/public/serviceStatus";
import { useT } from "@/lib/i18n";
import { notCopied } from "@/ui/atoms/excerpt";
import { iconGlyph } from "@/ui/icons/index";
import { Elapsed } from "@/ui/atoms/index";

const styles = stylex.create({
  line: { pointerEvents: "none" },
  after: (delay: string) => ({ animationDelay: delay }),
});

/** Keeps the place of what comes next, and says that the model is at it. */
export function ThinkingLine({ since, delay }: { since?: number; delay?: string }) {
  const t = useT();
  const visible = useContentVisible();
  // Out of reach, nobody can tell what the model is doing.
  const away = useRuntimeAway();
  if (!visible || away) return null;
  return (
    <div
      {...notCopied}
      {...stylex.props(vocab.appearLate, styles.line, delay !== undefined && styles.after(delay))}
    >
      <ActivityLine
        active
        icon={iconGlyph("brain")}
        label={t("message.thinking")}
        status={since !== undefined && <Elapsed since={since} />}
      />
    </div>
  );
}
