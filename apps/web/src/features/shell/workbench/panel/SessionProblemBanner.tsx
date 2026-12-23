import { useWorkspace } from "@/features/workspace/public/workspace";
import * as stylex from "@stylexjs/stylex";
import { useId } from "react";
import { AnimatePresence, motion } from "motion/react";
import { Icon } from "@/ui/index";
import { vocab, Button, Tooltip } from "@flame/ui";
import { refusedWithoutFolder } from "@/features/shell/workbench/panel/CwdMissingBanner";
import { describeSessionProblem, useActiveSessionProblem } from "@/features/agent/public/run";
import { useT } from "@/lib/i18n/index";
import { useMotion } from "@/lib/motion";
import { openWorkspaceClientDiagnostics } from "@/features/workspace/public/deeplinks";
import { showWorkspaceDock } from "@/features/workspace/public/navigation";
import { shellStyles as sh } from "@/features/shell/workbench/shellStyles";
import { font, space, type as typeStep } from "@flame/ui/tokens.stylex";
const styles = stylex.create({
  sans: { fontFamily: font.sans },
  glyph: { marginTop: space.s0_5 },
});

export function SessionProblemBanner() {
  const { disclosureExitTransition, disclosureTransition } = useMotion();
  const workspaceAccess = useWorkspace();

  const t = useT();
  const headlineId = useId();
  const active = useActiveSessionProblem();
  const notice = refusedWithoutFolder(active) ? null : active;
  const unconfirmed = Boolean(notice?.error.lossReason);
  const problem = notice && { ...describeSessionProblem(t, notice.error), dismiss: notice.dismiss };

  return (
    <AnimatePresence initial={false}>
      {problem && (
        <motion.div
          role={unconfirmed ? undefined : "alert"}
          data-session-run-problem={notice?.runId}
          aria-labelledby={notice?.runId ? headlineId : undefined}
          tabIndex={notice?.runId ? -1 : undefined}
          initial={{ opacity: 0, y: 6 }}
          animate={{ opacity: 1, y: 0 }}
          exit={{ opacity: 0, y: 6, transition: disclosureExitTransition }}
          transition={disclosureTransition}
          className={stylex.props(sh.bannerCard, styles.sans, vocab.ink).className}
        >
          <Icon
            name="alert"
            size="md"
            className={
              stylex.props(styles.glyph, unconfirmed ? vocab.warning : vocab.danger).className
            }
          />
          <div {...stylex.props(vocab.min)}>
            <div id={headlineId} {...stylex.props(sh.bannerBody, vocab.strong, typeStep.uiMd)}>
              {problem.headline}
            </div>
            {problem.detail && (
              <div {...stylex.props(sh.bannerBody, sh.selectable, vocab.muted, typeStep.uiSm)}>
                {problem.detail}
              </div>
            )}
            <div {...stylex.props(sh.bannerActions)}>
              <Button
                variant="ghost"
                size="sm"
                onClick={(event) =>
                  showWorkspaceDock(workspaceAccess, undefined, event.currentTarget)
                }
              >
                {t("runError.action.context")}
              </Button>
              <Button
                variant="ghost"
                size="sm"
                onClick={(event) =>
                  openWorkspaceClientDiagnostics(workspaceAccess, event.currentTarget)
                }
              >
                {t("runError.action.diagnostics")}
              </Button>
            </div>
          </div>
          <Tooltip>
            <Button
              aria-label={t("runError.action.dismiss")}
              onClick={problem.dismiss}
              variant="ghost"
              isIconOnly
              size="sm"
            >
              <Icon name="x" size="xs" />
            </Button>
            <Tooltip.Content>{t("runError.action.dismiss")}</Tooltip.Content>
          </Tooltip>
        </motion.div>
      )}
    </AnimatePresence>
  );
}
