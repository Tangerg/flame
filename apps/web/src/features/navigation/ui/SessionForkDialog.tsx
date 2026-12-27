import * as stylex from "@stylexjs/stylex";
import { useEffect, useRef, useState } from "react";
import {
  ChoiceList,
  ChoiceOption,
  CodeBlock,
  Disclosure,
  FormDialog,
  FormField,
  Metadata,
  Notice,
  Select,
  Skeleton,
  SkeletonGroup,
} from "@flame/ui";
import { useCodeActionLabels } from "@/ui/index";
import { radius, space } from "@flame/ui/tokens.stylex";
import { worktreeLabels } from "@/features/workspace/public/queries";
import {
  isErrorType,
  MutationJournalOwnershipError,
  mutationSettlementIsUnknown,
} from "@flame/runtime-client";
import type { ObservedSession } from "@/features/agent/public/sessionView";
import {
  useSessionFork,
  type AgentSessionSummary,
  type SessionForkReview,
} from "@/features/agent/public/session";
import { useRuntimeCapability } from "@/features/connection/public/capabilities";
import { useComposer } from "@/features/composer/public/composer";
import { useRuntimeCommandsAvailable } from "@/features/connection/public/serviceStatus";
import { useWorkIndexActions } from "@/features/navigation/public/workIndex";
import { useT } from "@/lib/i18n";
import { rpcErrorText } from "@/lib/rpcErrors";

const styles = stylex.create({
  destination: { display: "flex", flexDirection: "column", gap: space.s2, minWidth: 0 },
  pending: { height: "var(--control-height-md)", borderRadius: radius.field },
  path: { display: "block", overflowWrap: "anywhere", userSelect: "text" },
  patch: { "--code-max-height": "min(24rem, 40dvh)" },
});

type Location = "shared" | "existing" | "new";

type WorktreeReview =
  | {
      kind: "existing";
      worktrees: Awaited<ReturnType<ReturnType<typeof useSessionFork>["listWorktrees"]>>;
    }
  | SessionForkReview;

interface ReviewError {
  message: string;
  action?: "reopen" | "check";
}

function reviewError(failure: unknown, fallback: string): ReviewError {
  return {
    message: rpcErrorText(failure) ?? fallback,
    action:
      isErrorType(failure, "history_changed") || isErrorType(failure, "version_conflict")
        ? "reopen"
        : undefined,
  };
}

export function SessionForkDialog({
  session,
  close,
  finalFocus,
}: {
  session: ObservedSession & Pick<AgentSessionSummary, "workspace">;
  close(): void;
  finalFocus(): HTMLElement | false;
}) {
  const t = useT();
  const {
    workspaceId,
    workspace: { path: workspacePath, repositoryId },
    projectId,
  } = session;
  const title = t("session.fork.title");
  const codeLabels = useCodeActionLabels();
  const selectedLocation = useRef<HTMLButtonElement>(null);
  const { preview, listWorktrees, confirm } = useSessionFork();
  const actions = useWorkIndexActions();
  const composer = useComposer();
  const available = useRuntimeCommandsAvailable();
  const canUseWorktrees = useRuntimeCapability("git") && !!workspaceId && !!repositoryId;
  const [choice, setChoice] = useState<Location>("shared");
  const [open, setOpen] = useState(true);
  const onClosed = useRef<(() => void) | null>(null);
  const [existingId, setExistingId] = useState<string | null>(null);
  const [review, setReview] = useState<WorktreeReview>();
  const [error, setError] = useState<ReviewError>();
  const [submitting, setSubmitting] = useState(false);
  const check = error?.action === "check";
  const locked = submitting || !!error?.action;
  const location = canUseWorktrees ? choice : "shared";

  useEffect(() => {
    if (!available || !workspaceId || review?.kind === location || error) return;
    const request = new AbortController();
    const result: Promise<WorktreeReview> =
      location === "existing"
        ? listWorktrees(workspaceId, request.signal).then((worktrees) => ({
            kind: "existing",
            worktrees,
          }))
        : preview(session, location, request.signal);
    void result.then(
      (value) => {
        if (!request.signal.aborted) setReview(value);
      },
      (failure: unknown) => {
        if (!request.signal.aborted)
          setError(reviewError(failure, t("session.fork.locationError")));
      },
    );
    return () => request.abort();
  }, [available, location, workspaceId, session, listWorktrees, preview, review, error, t]);

  const choices: { value: Location; label: string; description: string }[] = [
    {
      value: "shared",
      label: t("session.fork.shared"),
      description: t("session.fork.sharedDescription"),
    },
  ];
  if (canUseWorktrees) {
    choices.push(
      {
        value: "existing",
        label: t("session.fork.existing"),
        description: t("session.fork.existingDescription"),
      },
      {
        value: "new",
        label: t("session.fork.new"),
        description: t("session.fork.newDescription"),
      },
    );
  }
  const existing =
    location === "existing" && review?.kind === "existing" ? review.worktrees : undefined;
  const selectedWorktree = existing?.find((worktree) => worktree.id === existingId);
  const proposal = review?.kind === location && review.kind !== "existing" ? review : undefined;
  const destination =
    location === "shared"
      ? workspacePath
      : proposal?.kind === "new"
        ? proposal.destination
        : selectedWorktree?.path;
  const existingLabels = worktreeLabels(existing?.map((tree) => tree.id) ?? [], t);
  const byTitle = Map.groupBy(existing ?? [], (tree) => tree.title);
  const loading = available && !!workspaceId && !existing && !proposal && !error;
  const canSubmit =
    check || (available && Boolean(destination && (selectedWorktree || proposal)) && !locked);

  const apply = async () => {
    if (!canSubmit) return;
    if (check) {
      onClosed.current = () => {
        actions.selectSession(session.id);
        composer.focus();
      };
      setOpen(false);
      return;
    }
    setSubmitting(true);
    setError(undefined);
    try {
      if (selectedWorktree && workspaceId) {
        const worktrees = await listWorktrees(workspaceId);
        const current = worktrees.find((tree) => tree.id === selectedWorktree.id);
        if (
          current?.workspaceId !== selectedWorktree.workspaceId ||
          current.path !== selectedWorktree.path
        ) {
          setReview({ kind: "existing", worktrees });
          setExistingId(null);
          setError({ message: t("session.fork.worktreeChanged") });
          return;
        }
        const folder = { workspaceId: current.workspaceId, path: current.path };
        onClosed.current = () => actions.startSessionInFolder(folder, projectId);
      } else if (proposal) {
        await confirm(proposal.review);
      } else return;
      setOpen(false);
    } catch (failure) {
      if (
        proposal &&
        (mutationSettlementIsUnknown(failure) || failure instanceof MutationJournalOwnershipError)
      ) {
        setError({
          message: t(
            proposal.kind === "new" ? "session.unfinished.worktree" : "session.unfinished.fork",
          ),
          action: "check",
        });
      } else if (isErrorType(failure, "workspace_changed")) {
        setReview(undefined);
        setError(
          location === "shared"
            ? { message: t("session.fork.folderChanged"), action: "reopen" }
            : { message: t("session.fork.worktreeChanged") },
        );
      } else {
        const problem = reviewError(failure, t("session.error.fork"));
        if (
          problem.action === "reopen" ||
          isErrorType(failure, "preview_changed") ||
          isErrorType(failure, "preview_expired")
        )
          setReview(undefined);
        setError(problem);
      }
    } finally {
      setSubmitting(false);
    }
  };

  const failure = check
    ? error.message
    : !available
      ? t("rpcError.unreachable")
      : !workspaceId || (location === "shared" && !workspacePath)
        ? t("rpcError.workspace_unavailable")
        : error?.message;
  const retry = available && error && !error.action && !review;

  return (
    <FormDialog
      open={open}
      title={title}
      initialFocus={canUseWorktrees ? selectedLocation : undefined}
      finalFocus={() => (onClosed.current ? false : finalFocus())}
      onClose={() => setOpen(false)}
      onOpenChangeComplete={(visible) => {
        if (visible) return;
        close();
        onClosed.current?.();
      }}
      submitLabel={t(
        check
          ? "session.fork.returnToSource"
          : location === "existing"
            ? "session.fork.start"
            : "session.fork.confirm",
      )}
      cancelLabel={t(check ? "common.close" : "common.cancel")}
      onSubmit={() => void apply()}
      disabled={!canSubmit}
      isPending={submitting}
      feedback={
        failure && (
          <Notice
            status={check ? "warning" : "danger"}
            action={
              retry
                ? {
                    label: t("common.retry"),
                    onClick: () => setError(undefined),
                    finalFocus: canUseWorktrees ? selectedLocation : undefined,
                  }
                : undefined
            }
          >
            {failure}
          </Notice>
        )
      }
    >
      {check ? null : canUseWorktrees ? (
        <ChoiceList
          multiple={false}
          value={[location]}
          values={choices.map(({ value }) => value)}
          aria-label={t("session.directory.path")}
          pending={locked}
          onValueChange={([value]) => {
            const next = choices.find((entry) => entry.value === value)?.value;
            if (next && next !== location) {
              setChoice(next);
              setReview(undefined);
              setError(undefined);
              setExistingId(null);
            }
          }}
        >
          {choices.map(({ value, label, description }) => (
            <ChoiceOption
              key={value}
              ref={value === location ? selectedLocation : undefined}
              multiple={false}
              value={value}
              selected={value === location}
              label={label}
              description={description}
              pending={locked}
            />
          ))}
        </ChoiceList>
      ) : (
        <p>{t("session.fork.sharedDescription")}</p>
      )}
      {!check && (
        <div {...stylex.props(styles.destination)}>
          {loading && (
            <SkeletonGroup label={t("common.loading")}>
              <Skeleton {...stylex.props(styles.pending)} />
            </SkeletonGroup>
          )}
          {existing &&
            (existing.length > 0 ? (
              <FormField label={t("session.fork.chooseWorktree")}>
                <Select
                  placeholder={t("session.fork.chooseWorktree")}
                  disabled={submitting}
                  value={selectedWorktree?.id ?? null}
                  onValueChange={(id) => {
                    setExistingId(id);
                    setError(undefined);
                  }}
                  options={existing.map(({ id, title, path }) => {
                    const folder = existingLabels.get(id)!;
                    const named = title && byTitle.get(title)?.length === 1;
                    return {
                      value: id,
                      label: named ? title : folder,
                      description: named ? folder : title,
                      title: path,
                    };
                  })}
                />
              </FormField>
            ) : (
              <Metadata role="status">{t("session.fork.noWorktrees")}</Metadata>
            ))}
          {destination && (
            <Metadata>
              <code dir="ltr" {...stylex.props(styles.path)}>
                {destination}
              </code>
            </Metadata>
          )}
          {proposal?.kind === "new" && proposal.patch && (
            <Disclosure summary={t("session.fork.reviewPatch")}>
              <div {...stylex.props(styles.patch)}>
                <CodeBlock
                  label={t("session.fork.reviewPatch")}
                  language="diff"
                  labels={codeLabels}
                >
                  {proposal.patch}
                </CodeBlock>
              </div>
            </Disclosure>
          )}
        </div>
      )}
    </FormDialog>
  );
}
