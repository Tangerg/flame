import { useLayoutEffect, useRef, useState } from "react";
import { failureText, ResultCheck, type Translate } from "@flame/component-sdk";
import {
  ContentVisibility,
  Notice,
  RecordActions,
  SplitButton,
  useContentVisible,
} from "@flame/ui";
import { SessionPicker, type SessionSearch } from "./SessionPicker";
import {
  startOrResumeSession,
  type TaskSessionResult,
  type Worktree,
  type WorktreeContext,
} from "./worktrees";

type Issue =
  | Extract<TaskSessionResult, { state: "unknown" }>
  | { state: "changed" | "missing"; observed: Worktree }
  | { state: "failed"; observed: Worktree; error: unknown };

type Attempt = { pending: boolean; issue?: Issue };

export function useSessionAttempts() {
  const [attempts, setAttempts] = useState(() => new Map<string, Attempt>());
  return {
    get: (id: string) => attempts.get(id),
    update(id: string, attempt?: Attempt) {
      setAttempts((previous) => {
        const next = new Map(previous);
        if (attempt) {
          next.set(id, attempt);
        } else {
          next.delete(id);
        }
        return next;
      });
    },
  };
}

export function WorktreeSession({
  t,
  locale,
  context,
  worktree,
  workspaceId,
  attempts,
  reload,
  reloading,
}: {
  t: Translate;
  locale: string;
  context: WorktreeContext;
  worktree: Worktree;
  workspaceId: string;
  attempts: ReturnType<typeof useSessionAttempts>;
  reload(): void;
  reloading: boolean;
}) {
  const { openTaskSession, runtime, signal, track } = context;
  const { session, sessionIssue } = worktree;
  const [search, setSearch] = useState<SessionSearch>();
  const { pending = false, issue: failure } = attempts.get(workspaceId) ?? {};
  const issue =
    failure?.state === "unknown" || failure?.observed === worktree
      ? failure
      : undefined;
  const visible = useContentVisible();
  const showing = useRef(false);
  useLayoutEffect(() => {
    showing.current = visible;
    return () => {
      showing.current = false;
    };
  }, [visible]);

  /** Tells what stood in the way of the Session. */
  const enter = async (): Promise<Issue | undefined> => {
    const target = await track((active) =>
      startOrResumeSession(
        runtime.sessions,
        {
          workspaceId,
          displayed: session,
          projectId: context.project?.id,
          retry: issue?.state === "unknown" ? issue.command : undefined,
        },
        active,
      ),
    );
    if (signal.aborted) return;
    if (target.state === "changed") return { ...target, observed: worktree };
    if (target.state !== "ready") return target;
    // A Session that came after the reader had left does not call them back.
    if (showing.current) {
      const outcome = await openTaskSession?.(workspaceId, target.session.id);
      if (outcome === "missing") return { state: outcome, observed: worktree };
    }
    if (!signal.aborted && (!session || issue?.state === "unknown")) reload();
  };

  const open = async () => {
    if (pending || !openTaskSession) return;
    attempts.update(workspaceId, { pending: true, issue });
    const problem = await enter().catch((error: unknown): Issue => ({
      state: "failed",
      observed: worktree,
      error,
    }));
    if (signal.aborted) return;
    attempts.update(workspaceId, problem && { pending: false, issue: problem });
  };

  if (issue?.state === "unknown") {
    return (
      <ResultCheck t={t} error={issue.error} check={open} checking={pending} />
    );
  }

  if (
    sessionIssue ||
    issue?.state === "changed" ||
    issue?.state === "missing"
  ) {
    const unread = sessionIssue?.error;
    return (
      <Notice
        status={unread ? "danger" : "warning"}
        title={unread ? t("sessionUnread") : undefined}
        action={{
          label: t(unread ? "common.retry" : "common.refresh"),
          isPending: reloading,
          onClick: reload,
        }}
      >
        {unread
          ? failureText(unread, t)
          : issue?.state === "changed"
            ? t("sessionChanged")
            : t("common.sessionMissing")}
      </Notice>
    );
  }
  if (!openTaskSession) return null;
  const multiple = session && (worktree.location?.sessionCount ?? 0) > 1;
  return (
    <>
      <RecordActions>
        <SplitButton
          picker={
            multiple
              ? {
                  label: t("choose"),
                  open: !!search,
                  onOpen: () => setSearch({ query: "", cursors: [] }),
                }
              : undefined
          }
          variant="tertiary"
          pending={pending ? "primary" : undefined}
          onClick={() => void open()}
        >
          {t(session ? "common.openSession" : "start")}
        </SplitButton>
      </RecordActions>
      {multiple && (
        <ContentVisibility visible={!!search}>
          <SessionPicker
            t={t}
            locale={locale}
            context={context}
            workspaceId={workspaceId}
            search={search}
            onChange={setSearch}
          />
        </ContentVisibility>
      )}
      {issue?.state === "failed" && (
        <Notice status="danger" title={t("sessionFailed")}>
          {failureText(issue.error, t)}
        </Notice>
      )}
    </>
  );
}
