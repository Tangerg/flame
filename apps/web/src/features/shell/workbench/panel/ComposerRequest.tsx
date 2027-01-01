import * as stylex from "@stylexjs/stylex";
import { useEffect, useLayoutEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { AnimatePresence, motion, useIsPresent } from "motion/react";
import type { Request } from "@flame/runtime-client/wire";
import { ButtonPrimitive, Link, themeTransition, type RequestCardHandle } from "@flame/ui";
import { space } from "@flame/ui/tokens.stylex";
import type { TranscriptRow } from "@/features/agent/public/conversation";
import { useRequestInTurn } from "@/features/agent/public/hitl";
import { useAgentSessionSummary } from "@/features/agent/public/session";
import { RequestForm, subagentName, subagentsOf } from "@/features/chat/public/message/rendering";
import { ToolPathRoot } from "@/features/chat/public/tools/rendering";
import { useComposer } from "@/features/composer/public/composer";
import { focusComposer } from "@/features/composer/public/focus";
import { useNotifications } from "@/features/notifications/public/notifier";
import { openWorkspaceSubagentRun } from "@/features/workspace/public/navigation";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { useT } from "@/lib/i18n/index";
import { useTranscriptActions, useTranscriptReveal } from "@/ui/agent/transcript-reader";
import { useStepResize } from "@/ui/atoms/use-step-resize";
import { useContentVisible } from "@/ui/index";
import { useReadingKeys } from "./useReadingKeys";

const styles = stylex.create({
  row: {
    display: "grid",
    flexShrink: 0,
    gridTemplateColumns: "minmax(0, 1fr)",
    // The card comes out from behind the draft. Its shadow stays whole on the other sides.
    clipPath: "inset(-3rem -3rem 0)",
  },
  rising: { minHeight: 0 },
  frame: {
    display: "flex",
    flexDirection: "column",
    paddingBlockEnd: space.s2,
    // Leave the resting draft and Stop visible when both can fit.
    maxHeight: `min(var(--composer-available-height) - var(--composer-floor-padding), max(15rem, var(--composer-frame-height, 100dvh) * 0.56))`,
  },
});

function Asker({ request, rows }: { request: Request; rows: readonly TranscriptRow[] }) {
  const t = useT();
  const workspace = useWorkspace();
  const { runId } = request;
  const call = useMemo(
    () => subagentsOf(rows).find(({ run }) => run.id === runId)?.call,
    [rows, runId],
  );
  return (
    <Link
      quiet
      render={
        <ButtonPrimitive
          onClick={({ currentTarget }) => openWorkspaceSubagentRun(workspace, runId, currentTarget)}
        />
      }
    >
      {subagentName(t, call)}
    </Link>
  );
}

function Rising({ children }: { children: ReactNode }) {
  const isPresent = useIsPresent();
  return (
    <motion.div
      data-slot="composer-request"
      inert={!isPresent}
      initial={{ gridTemplateRows: "0fr", opacity: 0 }}
      animate={{ gridTemplateRows: "1fr", opacity: 1 }}
      exit={{ gridTemplateRows: "0fr", opacity: 0, transition: themeTransition.fast }}
      transition={themeTransition.med}
      {...stylex.props(styles.row)}
    >
      <div {...stylex.props(styles.rising)}>{children}</div>
    </motion.div>
  );
}

/**
 * Where everything that waits for the reader is answered, one request after another. The
 * conversation only marks the step that waits.
 */
export function ComposerRequest({
  sessionId,
  rows,
}: {
  sessionId: string;
  rows: readonly TranscriptRow[];
}) {
  const t = useT();
  const composer = useComposer();
  const visible = useContentVisible();
  const { messages } = useNotifications();
  const reveal = useTranscriptReveal();
  const transcript = useTranscriptActions();
  const wanted = reveal?.kind === "request" ? reveal : undefined;
  const [picked, setPicked] = useState(wanted?.itemId);
  if (wanted && wanted.itemId !== picked) setPicked(wanted.itemId);
  const { request, others } = useRequestInTurn(picked);
  const { data: session } = useAgentSessionSummary(sessionId);
  const card = useRef<RequestCardHandle>(null);
  const id = request?.id;
  const frame = useStepResize(id ?? "", { clips: false });
  const place = useRef<HTMLDivElement>(null);
  const hasFocus = useRef(false);
  useReadingKeys(place);

  useEffect(() => {
    if (!visible || !wanted) return;
    if (request?.itemId === wanted.itemId) {
      card.current?.open();
    } else {
      messages.notify("info", t("taskOverview.requestUnavailable"));
    }
    transcript?.setReveal((current) => (current === wanted ? null : current));
  }, [visible, wanted, request, transcript, messages, t]);

  // The next request takes over the focus, and after the last one the draft does.
  useLayoutEffect(() => {
    if (!hasFocus.current) return;
    if (id) {
      card.current?.open();
    } else {
      focusComposer(composer);
    }
  }, [id, composer]);

  return (
    <div
      ref={place}
      onFocus={() => {
        hasFocus.current = true;
      }}
      onBlur={({ currentTarget, relatedTarget }) => {
        if (!currentTarget.contains(relatedTarget)) hasFocus.current = false;
      }}
    >
      <ToolPathRoot value={session?.workspace.path}>
        <AnimatePresence initial={false}>
          {request && (
            <Rising key="request">
              <div ref={frame} {...stylex.props(styles.frame)}>
                <RequestForm
                  key={request.id}
                  request={request}
                  handle={card}
                  asker={
                    request.runId !== request.rootRunId && <Asker request={request} rows={rows} />
                  }
                  note={others > 0 ? t("request.others", { count: others }) : undefined}
                />
              </div>
            </Rising>
          )}
        </AnimatePresence>
      </ToolPathRoot>
    </div>
  );
}
