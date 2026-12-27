import * as stylex from "@stylexjs/stylex";
import { color, radius, space, type as typeStep } from "@flame/ui/tokens.stylex";
import { AnimatePresence, motion } from "motion/react";
import { type ReactNode } from "react";
import { useMotion } from "@/lib/motion";

const styles = stylex.create({
  tray: {
    display: "flex",
    flexDirection: "column",
    minWidth: 0,
    // Its sides land where the composer's top edge is already straight.
    marginInline: radius.composer,
    overflow: "clip",
    borderTopLeftRadius: radius.card,
    borderTopRightRadius: radius.card,
    backgroundColor: "var(--app-composer-tray-surface)",
    color: color.foreground,
    WebkitBackdropFilter: "var(--composer-tray-backdrop)",
    backdropFilter: "var(--composer-tray-backdrop)",
  },
  row: { display: "grid" },
  fold: { minWidth: 0, minHeight: 0, overflow: "clip" },
  notice: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    justifyContent: "space-between",
    minWidth: 0,
    gap: space.s1,
    paddingInline: space.s1,
    paddingBlock: space.s1,
  },
  state: {
    display: "flex",
    flexGrow: 1,
    flexBasis: "min(100%, 12rem)",
    alignItems: "center",
    minWidth: 0,
    minHeight: "var(--control-height-sm)",
    gap: space.s1_5,
    paddingInline: space.s2,
    color: color.muted,
  },
  text: { minWidth: 0, overflowWrap: "anywhere" },
  action: { minWidth: 0, maxWidth: "100%", marginInlineStart: "auto" },
});

export function AgentComposerTray({ children }: { children: ReactNode }) {
  return (
    <div data-slot="composer-top-tray-surface" {...stylex.props(styles.tray)}>
      {children}
    </div>
  );
}

function Fold({ children }: { children: ReactNode }) {
  const { disclosureTransition } = useMotion();
  return (
    // Animating the height lays the closed row out once to measure it, which moves the
    // conversation above.
    <motion.div
      initial={{ gridTemplateRows: "0fr" }}
      animate={{ gridTemplateRows: "1fr" }}
      exit={{ gridTemplateRows: "0fr" }}
      transition={disclosureTransition}
      {...stylex.props(styles.row)}
    >
      <div {...stylex.props(styles.fold)}>{children}</div>
    </motion.div>
  );
}

/** Unfolds into the tray and folds away behind the composer. Rows that trade places keep its height. */
export function AgentTrayRow({ shown, children }: { shown: boolean; children: ReactNode }) {
  return <AnimatePresence initial={false}>{shown && <Fold>{children}</Fold>}</AnimatePresence>;
}

interface NoticeProps {
  mark: ReactNode;
  action?: ReactNode;
  children: ReactNode;
}

function Notice({ mark, action, children }: NoticeProps) {
  return (
    <div data-slot="tray-notice" {...stylex.props(styles.notice)}>
      <span role="status" {...stylex.props(styles.state, typeStep.uiSm)}>
        {mark}
        <span {...stylex.props(styles.text)}>{children}</span>
      </span>
      {action && <div {...stylex.props(styles.action)}>{action}</div>}
    </div>
  );
}

/** One quiet sentence about the window, with at most one thing to do about it. */
export function AgentTrayNotice({ shown, ...notice }: NoticeProps & { shown: boolean }) {
  return (
    <AgentTrayRow shown={shown}>
      <Notice {...notice} />
    </AgentTrayRow>
  );
}

/** One such sentence for each thing of a kind. */
export function AgentTrayNotices({
  notices,
}: {
  notices: readonly (NoticeProps & { id: string })[];
}) {
  return (
    <AnimatePresence initial={false}>
      {notices.map(({ id, ...notice }) => (
        <Fold key={id}>
          <Notice {...notice} />
        </Fold>
      ))}
    </AnimatePresence>
  );
}
