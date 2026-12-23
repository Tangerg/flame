import * as stylex from "@stylexjs/stylex";
import { AnimatePresence, motion } from "motion/react";
import { useRef, useState, type ReactNode } from "react";
import { Button, vocab } from "@flame/ui";
import { isLoopbackEndpoint } from "@flame/runtime-client";
import { color, space, type as typeStep, weight } from "@flame/ui/tokens.stylex";
import {
  useActiveSession,
  useActiveSessionId,
  type AgentSessionSummary,
} from "@/features/agent/public/session";
import { RuntimeLocation } from "@/features/connection/public/runtimeLocation";
import { useRuntimeCommandsAvailable } from "@/features/connection/public/serviceStatus";
import { MoveToProjectDialog, useProjects } from "@/features/projects/public/projects";
import { useT } from "@/lib/i18n/index";
import { useMotion } from "@/lib/motion";
import { Icon } from "@/ui/index";
import { type IconName } from "@/ui/icons/index";
import { PathLabel } from "@/ui/atoms/path-label";
import { FolderPicker } from "./FolderPicker";
import { useSessionEnvironment } from "./SessionEnvironment";

const styles = stylex.create({
  // Text starts where the other tray rows start; a button's fill bleeds past it.
  row: {
    display: "flex",
    alignItems: "center",
    minWidth: 0,
    gap: space.s1,
    paddingInline: space.s1,
    paddingBlock: space.s1,
  },
  trigger: {
    "--button-fg": color.muted,
    maxWidth: "min(50%, 20rem)",
    paddingInline: space.s2,
    gap: space.s1_5,
    fontWeight: weight.regular,
  },
  choose: { "--button-fg": color.accentSoftForeground },
  fact: {
    display: "flex",
    alignItems: "center",
    minWidth: 0,
    gap: space.s1_5,
    paddingInline: space.s2,
    color: color.muted,
  },
});

function Fact({ icon, label, children }: { icon: IconName; label: string; children: ReactNode }) {
  const { disclosureTransition } = useMotion();
  return (
    <motion.span
      initial={{ opacity: 0 }}
      animate={{ opacity: 1 }}
      transition={disclosureTransition}
      title={label}
      {...stylex.props(styles.fact, typeStep.uiSm)}
    >
      <Icon name={icon} size="sm" className={stylex.props(vocab.hold).className} />
      <span className="sr-only">{label}</span>
      <bdi {...stylex.props(vocab.truncate)}>{children}</bdi>
    </motion.span>
  );
}

/** Where a new session will work. It folds away behind the composer once the work starts. */
export function ComposerEnvironment({ shown }: { shown: boolean }) {
  const t = useT();
  const { disclosureTransition, disclosureExitTransition } = useMotion();
  const sessionId = useActiveSessionId();
  const session = useActiveSession();
  const workspace = session?.workspace;
  const { connection, onThisComputer, checkout, checkoutLabel } = useSessionEnvironment(
    shown && workspace?.availability === "available" ? workspace.id : undefined,
  );
  const elsewhere = connection && !onThisComputer && !isLoopbackEndpoint(connection.endpoint);

  return (
    <AnimatePresence initial={false}>
      {shown && (!sessionId || session) && (
        <motion.div
          initial={{ height: 0 }}
          animate={{ height: "auto", transition: disclosureTransition }}
          exit={{ height: 0, transition: disclosureExitTransition }}
        >
          <div
            role="group"
            aria-label={t("session.environment.label")}
            {...stylex.props(styles.row)}
          >
            <FolderPicker session={session} placement="top start">
              {({ name, busy, hasMenu, props }) => (
                <Button
                  {...props}
                  aria-label={name ? t("composer.folder.change", { folder: name }) : undefined}
                  className={
                    stylex.props(styles.trigger, vocab.min, !name && styles.choose).className
                  }
                  variant="ghost"
                  size="sm"
                  isPending={busy}
                >
                  <Icon name="folder" size="sm" className={stylex.props(vocab.hold).className} />
                  {name ? <PathLabel suffix={name} /> : <span>{t("composer.folder.choose")}</span>}
                  {hasMenu && (
                    <Icon
                      name="chevron-down"
                      size="xs"
                      className={stylex.props(vocab.hold, vocab.muted).className}
                    />
                  )}
                </Button>
              )}
            </FolderPicker>
            {session?.projectId && <ProjectPicker session={session} />}
            {checkout && (
              <Fact icon="git-branch" label={t(checkoutLabel)}>
                {checkout.branch ?? `${t("session.environment.detached")} ${checkout.head ?? ""}`}
              </Fact>
            )}
            {elsewhere && (
              <Fact icon="server" label={t("connection.location.label")}>
                <RuntimeLocation endpoint={connection.endpoint} onThisComputer={false} />
              </Fact>
            )}
          </div>
        </motion.div>
      )}
    </AnimatePresence>
  );
}

function ProjectPicker({ session }: { session: AgentSessionSummary }) {
  const t = useT();
  const projects = useProjects();
  const canChange = useRuntimeCommandsAvailable();
  const trigger = useRef<HTMLButtonElement>(null);
  const [moving, setMoving] = useState(false);
  const project = projects.data?.find((candidate) => candidate.id === session.projectId);
  const name = project?.name ?? t(projects.isPending ? "common.loading" : "projects.unknown");

  return (
    <>
      <Button
        ref={trigger}
        aria-label={t("composer.project.change", { project: name })}
        aria-haspopup="dialog"
        disabled={!canChange}
        title={t("projects.move.title")}
        className={stylex.props(styles.trigger, vocab.min).className}
        onClick={() => setMoving(true)}
        variant="ghost"
        size="sm"
      >
        <Icon name="blocks" size="sm" className={stylex.props(vocab.hold).className} />
        <span dir="auto" {...stylex.props(vocab.truncate)}>
          {name}
        </span>
      </Button>
      {moving && (
        <MoveToProjectDialog
          session={{ ...session, workspacePath: session.workspace.path }}
          finalFocus={trigger}
          onClose={() => setMoving(false)}
        />
      )}
    </>
  );
}
