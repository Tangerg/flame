import * as stylex from "@stylexjs/stylex";
import { useEffect, useId, useRef, useState, type RefObject } from "react";
import {
  Button,
  FormField,
  Metadata,
  Select,
  vocab,
  ListBox,
  Modal,
  ChoiceList,
  ChoiceOption,
} from "@flame/ui";
import { color, space, type, weight } from "@flame/ui/tokens.stylex";
import { workspaceLabels } from "@flame/ui/workspace-labels";
import { isErrorType } from "@flame/runtime-client";
import type { HistoryPreview } from "@flame/runtime-client/wire";
import { useSessionFork } from "@/features/agent/public/session";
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
  path: { display: "block", overflowWrap: "anywhere", userSelect: "text" },
  patch: { maxHeight: "32vh", overflow: "auto", overscrollBehavior: "contain" },
});

type Location = "shared" | "existing" | "new";

type WorktreeReview =
  | {
      kind: "existing";
      worktrees: Awaited<ReturnType<ReturnType<typeof useSessionFork>["listWorktrees"]>>;
    }
  | { kind: "new"; preview: { review: HistoryPreview; destination: string; patch: string } };

export function SessionForkDialog({
  session,
  close,
  finalFocus,
}: {
  session: { id: string; workspaceId?: string; workspacePath: string; projectId?: string };
  close(): void;
  finalFocus: RefObject<HTMLElement | null>;
}) {
  const t = useT();
  const { id, workspaceId, workspacePath, projectId } = session;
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
  const [error, setError] = useState<string>();
  const [reviewAttempt, setReviewAttempt] = useState(0);
  const [submitting, setSubmitting] = useState(false);
  const [sharedFolderChanged, setSharedFolderChanged] = useState(false);
  const location = canUseWorktrees ? choice : "shared";

  useEffect(() => {
    if (!available || !workspaceId || location === "shared") return;
    const request = new AbortController();
    const result: Promise<WorktreeReview> =
      location === "existing"
        ? listWorktrees(workspaceId, request.signal).then((worktrees) => ({
            kind: "existing",
            worktrees,
          }))
        : preview(id, request.signal).then((value) => ({ kind: "new", preview: value }));
    void result.then(
      (value) => {
        if (!request.signal.aborted) {
          setReview(value);
          setError(undefined);
        }
      },
      (failure: unknown) => {
        if (!request.signal.aborted) {
          setReview(undefined);
          setError(rpcErrorText(failure) ?? t("session.fork.locationError"));
        }
      },
    );
    return () => request.abort();
  }, [available, location, workspaceId, id, listWorktrees, preview, reviewAttempt, t]);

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
  const proposal = location === "new" && review?.kind === "new" ? review.preview : undefined;
  const destination =
    location === "shared" ? workspacePath : (selectedWorktree?.path ?? proposal?.destination);
  const existingLabels = workspaceLabels(existing?.map((tree) => tree.path) ?? []);
  const loading = available && location !== "shared" && !existing && !proposal && !error;
  const canSubmit = available && Boolean(destination) && !submitting && !sharedFolderChanged;

  const reload = () => {
    setReview(undefined);
    setError(undefined);
    setReviewAttempt((attempt) => attempt + 1);
  };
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
          setError(t("session.fork.worktreeChanged"));
          return;
        }
        const folder = { workspaceId: current.workspaceId, path: current.path };
        onClosed.current = () => actions.startSessionInFolder(folder, projectId);
      } else if (proposal) {
        await confirm({ sessionId: id, review: proposal.review });
      } else {
        await confirm({ sessionId: id, expectedWorkspaceId: workspaceId });
      }
      setOpen(false);
    } catch (failure) {
      if (
        isErrorType(failure, "version_conflict") ||
        isErrorType(failure, "preview_changed") ||
        isErrorType(failure, "workspace_changed")
      ) {
        if (location === "new") setReview(undefined);
        if (location === "shared") setSharedFolderChanged(true);
        setError(
          t(location === "shared" ? "session.fork.folderChanged" : "session.fork.worktreeChanged"),
        );
      } else {
        setError(rpcErrorText(failure) ?? t("session.error.fork"));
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
                  labelledBy={locationLabel}
                  pending={submitting || sharedFolderChanged}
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
                      pending={submitting || sharedFolderChanged}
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
                  {loading && <Metadata role="status">{t("common.loading")}</Metadata>}
                  {existing &&
                    (existing.length > 0 ? (
                      <FormField label={t("session.fork.chooseWorktree")}>
                        <Select
                          placeholder={t("session.fork.chooseWorktree")}
                          value={selectedWorktree?.id ?? null}
                          disabled={submitting}
                          onValueChange={setExistingId}
                          items={existing.map((tree) => ({
                            value: tree.id,
                            label: existingLabels.get(tree.path) ?? tree.path,
                            title: tree.path,
                          }))}
                        >
                          <Select.Trigger aria-label={t("session.fork.chooseWorktree")}>
                            <Select.Value />
                            <Select.Indicator />
                          </Select.Trigger>
                          <Select.Popover>
                            <ListBox>
                              {(option) => (
                                <ListBox.Item
                                  id={option.value}
                                  textValue={option.label}
                                  disabled={option.disabled}
                                >
                                  {option.label}
                                  <ListBox.ItemIndicator />
                                </ListBox.Item>
                              )}
                            </ListBox>
                          </Select.Popover>
                        </Select>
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
                  {proposal?.patch && (
                    <details>
                      <summary>{t("session.fork.reviewPatch")}</summary>
                      <pre {...stylex.props(styles.patch)}>{proposal.patch}</pre>
                    </details>
                  )}
                  {error && <Metadata role="alert">{error}</Metadata>}
                  {error && location !== "shared" && !review && available && (
                    <Button onClick={reload} variant="tertiary" size="sm">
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
