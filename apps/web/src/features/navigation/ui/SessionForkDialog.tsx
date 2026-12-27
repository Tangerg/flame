import * as stylex from "@stylexjs/stylex";
import { useEffect, useId, useRef, useState, type RefObject } from "react";
import {
  Button,
  FormField,
  Metadata,
  Select,
  vocab,
  Modal,
  ChoiceList,
  ChoiceOption,
  Skeleton,
  SkeletonGroup,
} from "@flame/ui";
import { color, radius, space, type, weight } from "@flame/ui/tokens.stylex";
import { workspaceLabels } from "@flame/ui/workspace-labels";
import { isErrorType } from "@flame/runtime-client";
import type { ObservedSession } from "@/features/agent/public/sessionView";
import { useSessionFork, type SessionForkReview } from "@/features/agent/public/session";
import { useRuntimeCapability } from "@/features/connection/public/capabilities";
import { useRuntimeCommandsAvailable } from "@/features/connection/public/serviceStatus";
import { useWorkIndexActions } from "@/features/navigation/public/workIndex";
import { useT } from "@/lib/i18n";
import { rpcErrorText } from "@/lib/rpcErrors";

const styles = stylex.create({
  option: { display: "grid", minWidth: 0, gap: space.s0_5 },
  label: { color: color.foreground, fontWeight: weight.medium },
  description: { color: color.muted },
  destination: { display: "grid", gap: space.s2, minWidth: 0 },
  pending: { height: "var(--control-height-md)", borderRadius: radius.field },
  path: { display: "block", overflowWrap: "anywhere", userSelect: "text" },
  patch: { maxHeight: "32vh", overflow: "auto", overscrollBehavior: "contain" },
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
  reopen?: boolean;
}

function reviewError(failure: unknown, fallback: string): ReviewError {
  return {
    message: rpcErrorText(failure) ?? fallback,
    reopen: isErrorType(failure, "history_changed") || isErrorType(failure, "version_conflict"),
  };
}

export function SessionForkDialog({
  session,
  close,
  finalFocus,
}: {
  session: ObservedSession & { workspacePath: string };
  close(): void;
  finalFocus: RefObject<HTMLElement | null>;
}) {
  const t = useT();
  const { workspaceId, workspacePath, projectId } = session;
  const title = t("session.fork.title");
  const locationLabel = useId();
  const firstLocation = useRef<HTMLButtonElement>(null);
  const { preview, listWorktrees, confirm } = useSessionFork();
  const actions = useWorkIndexActions();
  const available = useRuntimeCommandsAvailable();
  const canUseWorktrees = useRuntimeCapability("git") && !!workspaceId;
  const [choice, setChoice] = useState<Location>("shared");
  const [open, setOpen] = useState(true);
  const onClosed = useRef<(() => void) | null>(null);
  const [existingId, setExistingId] = useState<string | null>(null);
  const [review, setReview] = useState<WorktreeReview>();
  const [error, setError] = useState<ReviewError>();
  const [submitting, setSubmitting] = useState(false);
  const reopen = error?.reopen === true;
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
  const existingLabels = workspaceLabels(existing?.map((tree) => tree.path) ?? []);
  const loading = available && !!workspaceId && !existing && !proposal && !error;
  const canSubmit =
    available && Boolean(destination && (selectedWorktree || proposal)) && !submitting && !reopen;

  const apply = async () => {
    if (!canSubmit) return;
    setSubmitting(true);
    setError(undefined);
    try {
      if (selectedWorktree && workspaceId) {
        const worktrees = await listWorktrees(workspaceId);
        const current = worktrees.find((tree) => tree.id === selectedWorktree.id);
        if (current?.workspaceId !== selectedWorktree.workspaceId) {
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
      if (isErrorType(failure, "workspace_changed")) {
        setReview(undefined);
        setError(
          location === "shared"
            ? { message: t("session.fork.folderChanged"), reopen: true }
            : { message: t("session.fork.worktreeChanged") },
        );
      } else {
        const problem = reviewError(failure, t("session.error.fork"));
        if (
          problem.reopen ||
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

  return (
    <Modal
      open={open}
      onOpenChange={setOpen}
      onOpenChangeComplete={(visible) => {
        if (visible) return;
        close();
        onClosed.current?.();
      }}
    >
      <Modal.Backdrop isDismissable={!submitting} isKeyboardDismissDisabled={!!submitting}>
        <Modal.Container size="md" initialFocus={firstLocation} finalFocus={finalFocus}>
          <Modal.Dialog>
            <form
              onSubmit={(event) => {
                event.preventDefault();
                void apply();
              }}
              style={{ display: "contents" }}
            >
              <Modal.CloseTrigger aria-label={t("common.close")} disabled={!!submitting} />
              <Modal.Header>
                <Modal.Heading>{title}</Modal.Heading>
              </Modal.Header>
              <Modal.Body>
                <span id={locationLabel} className="sr-only">
                  {t("session.directory.path")}
                </span>
                <ChoiceList
                  multiple={false}
                  value={[location]}
                  values={choices.map(({ value }) => value)}
                  aria-labelledby={locationLabel}
                  pending={submitting || reopen}
                  onValueChange={([value]) => {
                    const next = choices.find((entry) => entry.value === value)?.value;
                    if (next && next !== location) {
                      setChoice(next);
                      setReview(undefined);
                      setError(undefined);
                    }
                  }}
                >
                  {choices.map(({ value, label, description }) => (
                    <ChoiceOption
                      key={value}
                      ref={value === "shared" ? firstLocation : undefined}
                      multiple={false}
                      value={value}
                      selected={value === location}
                      label={label}
                      description={description}
                      pending={submitting || reopen}
                    >
                      <span {...stylex.props(styles.option)}>
                        <span {...stylex.props(vocab.wrapText, styles.label)}>{label}</span>
                        <span {...stylex.props(vocab.wrapText, styles.description, type.uiSm)}>
                          {description}
                        </span>
                      </span>
                    </ChoiceOption>
                  ))}
                </ChoiceList>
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
                          onValueChange={setExistingId}
                          options={existing.map((tree) => ({
                            value: tree.id,
                            label: existingLabels.get(tree.path) ?? tree.path,
                            title: tree.path,
                          }))}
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
                    <details>
                      <summary>{t("session.fork.reviewPatch")}</summary>
                      <pre {...stylex.props(styles.patch)}>{proposal.patch}</pre>
                    </details>
                  )}
                  {error && <Metadata role="alert">{error.message}</Metadata>}
                  {error && !reopen && !review && available && (
                    <Button
                      type="button"
                      onClick={() => setError(undefined)}
                      variant="tertiary"
                      size="sm"
                    >
                      {t("common.retry")}
                    </Button>
                  )}
                </div>
              </Modal.Body>
              <Modal.Footer>
                <Button
                  type="button"
                  variant="tertiary"
                  onClick={() => setOpen(false)}
                  disabled={submitting}
                >
                  {t("common.cancel")}
                </Button>
                <Button
                  type="submit"
                  variant="primary"
                  disabled={!canSubmit}
                  isPending={submitting}
                  aria-busy={submitting}
                >
                  {t(location === "existing" ? "session.fork.start" : "session.fork.confirm")}
                </Button>
              </Modal.Footer>
            </form>
          </Modal.Dialog>
        </Modal.Container>
      </Modal.Backdrop>
    </Modal>
  );
}
