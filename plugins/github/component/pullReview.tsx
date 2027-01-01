import {
  useEffect,
  useRef,
  useState,
  useTransition,
  type RefObject,
} from "react";
import {
  CommandStatus,
  KeptStateNotice,
  SnapshotStatus,
  type ComposerReference,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";
import { GitPullRequest } from "@flame/icons/react";
import {
  Announcement,
  Button,
  DialogPresence,
  EmptyState,
  Notice,
  PanelFeedback,
  reveal,
  Switch,
  useFocusReturn,
  type ReviewReader,
} from "@flame/ui";
import { About } from "./about";
import {
  Above,
  Alone,
  Changes,
  FindingDraft,
  useReadingPlace,
  useReviewFiles,
} from "./changes";
import { Checks } from "./checks";
import { TaskDialog, type NewFinding, type Task } from "./dialogs";
import { Discussion } from "./discussion";
import { EarlierFindings, Findings } from "./findings";
import type { Finding, Operations, Pull } from "./operations";
import { pullKey, type Reference } from "./references";
import { refusalCode, refusalRemedy, refusalText } from "./refusals";
import { ReviewToolbar, type Part } from "./reviewToolbar";
import { useChanges } from "./useChanges";
import { useFindingDraft } from "./useFindingDraft";
import type { LinksState } from "./useLinks";
import { usePublication } from "./usePublication";
import { useReview } from "./useReview";

const NO_FINDINGS: readonly Finding[] = [];

export function PullReview({
  projectId,
  context,
  operations,
  links,
  reference,
  pull,
  part,
  reader,
  onPart,
  onVersion,
  onRemove,
  address,
  locale,
  t,
}: {
  projectId: string;
  context: WorkbenchContext;
  operations: Operations;
  links: LinksState;
  reference: Reference;
  /** What GitHub says of it, as far as that is known. */
  pull: Pull | undefined;
  part: Part;
  reader: RefObject<ReviewReader | null>;
  onPart(part: Part): void;
  /** Without an ID it is the newest version. */
  onVersion(id?: string): void;
  onRemove(): void;
  /** A link that others can open, to the version with this ID. */
  address(version: string | undefined): string | undefined;
  locale: string;
  t: Translate;
}) {
  const review = useReview(context, operations, reference, () => onVersion());
  const { reading, work, command, send } = review;
  const selected = work?.selected;
  const isNewest = selected !== undefined && selected.id === work?.latest;
  const isCurrent = isNewest && selected.headSha === work?.currentHead;
  const changes = useChanges(
    context,
    operations,
    reference,
    part === "changes" && isCurrent ? selected.headSha : undefined,
    reading.reload,
  );
  const changed =
    changes.value && changes.value.head === selected?.headSha
      ? changes.value
      : undefined;
  const draftScope = `${projectId}/${pullKey(reference)}`;
  const writing = useFindingDraft(
    context,
    operations,
    draftScope,
    selected?.id,
    command.idempotencyKey,
  );
  const place = useReadingPlace(writing, reader);
  const findings = work?.findings ?? NO_FINDINGS;
  const files = useReviewFiles(
    isCurrent ? changed?.files : undefined,
    findings,
    place,
    t,
  );
  const [task, setTask] = useState<Task>();
  const publication = usePublication(context, operations, reference, {
    scope: draftScope,
    current: isCurrent ? selected.headSha : undefined,
    published: () =>
      setTask((task) => (task?.kind === "comment" ? undefined : task)),
    moved: reading.reload,
  });
  const published = useRef<HTMLDivElement>(null);
  const [said, setSaid] = useState("");
  const [unquoted, setUnquoted] = useState(false);
  const [isInspecting, startInspecting] = useTransition();
  const { openedFrom, finalFocus } = useFocusReturn();

  // It stands below the button, which can be the last thing in view.
  useEffect(() => {
    if (published.current) reveal(published.current);
  }, [publication.address]);

  function begin(next: Task, opener: HTMLElement) {
    setSaid("");
    command.leave();
    if (next.kind === "comment") publication.command.leave();
    openedFrom(opener);
    setTask(next);
  }
  // A dialog that is on its way out must not close the next one.
  const end = (ended: Task) =>
    setTask((current) => (current === ended ? undefined : current));

  const inspect = () =>
    startInspecting(() =>
      send({}, (updated) => {
        if (selected && updated.selected?.id !== selected.id) {
          review.showNewest();
        }
      }),
    );
  const refresh = () =>
    isCurrent
      ? inspect()
      : startInspecting(() => send({ revision: selected?.id }));

  function record(
    finding: NewFinding,
    then: (id: string | undefined) => void,
    onUnknown?: (key: string) => void,
  ) {
    const known = new Set(findings.map(({ id }) => id));
    setSaid("");
    void send(
      { revision: selected?.id, finding },
      (work) => {
        setSaid(t("finding.recorded"));
        then(work.findings.find(({ id }) => !known.has(id))?.id);
      },
      onUnknown,
    );
  }

  const { addReference } = context.composer ?? {};
  const quote =
    addReference &&
    ((reference: ComposerReference) => setUnquoted(!addReference(reference)));

  // Why the version on the page is not the one that GitHub has now.
  const forward =
    !selected || isCurrent
      ? undefined
      : isNewest
        ? {
            text: t("version.behind"),
            label: t("version.inspect"),
            onClick: inspect,
            isPending: isInspecting,
            disabled: command.busy,
          }
        : {
            text: t("version.older"),
            label: t("version.newest"),
            onClick: review.showNewest,
            isPending: reading.loading,
          };

  const remedy = refusalRemedy(context, t);
  const feedback = (
    <>
      <Announcement>{said}</Announcement>
      <KeptStateNotice
        issues={[
          writing.issue,
          task?.kind === "comment" ? undefined : publication.issue,
        ]}
        t={t}
      />
      {!task && (
        <CommandStatus
          command={command}
          explain={refusalText}
          remedy={remedy}
          t={t}
        />
      )}
    </>
  );
  // A version that nobody inspected is missing, although its pull request is not.
  const isUnknownVersion =
    reference.revision !== undefined &&
    pull !== undefined &&
    refusalCode(reading.error) === "not_found";

  return (
    <>
      <ReviewToolbar
        part={part}
        onPart={onPart}
        files={files}
        view={place.view}
        versions={work?.versions ?? []}
        selected={selected}
        onVersion={(id) =>
          id === work?.latest ? review.showNewest() : onVersion(id)
        }
        isSwitching={
          reading.loading &&
          reference.revision !== undefined &&
          reference.revision !== selected?.id
        }
        refresh={{
          onClick: refresh,
          isPending: isInspecting,
          disabled: command.busy,
        }}
        link={address(selected?.id)}
        onRemove={links.has(reference) ? onRemove : undefined}
        t={t}
      />
      {part === "changes" && selected ? (
        forward ? (
          <>
            <Above>{feedback}</Above>
            <Alone
              title={t("changes.newestOnly")}
              action={
                <Button
                  variant="tertiary"
                  size="sm"
                  isPending={forward.isPending}
                  disabled={forward.disabled}
                  onClick={forward.onClick}
                >
                  {forward.label}
                </Button>
              }
            />
          </>
        ) : (
          <Changes
            key={selected.id}
            changed={changed?.files}
            files={files}
            findings={findings}
            place={place}
            limitReached={changed?.limitReached ?? false}
            feedback={
              <>
                {feedback}
                {changes.error !== undefined && (
                  <Notice
                    status="danger"
                    title={t("changes.failed")}
                    action={
                      remedy(changes.error) ?? {
                        label: t("common.retry"),
                        onClick: changes.reload,
                        isPending: changes.loading,
                      }
                    }
                  >
                    {refusalText(changes.error, t)}
                  </Notice>
                )}
              </>
            }
            command={command}
            onRecord={record}
            onDecide={({ id }, opener) =>
              begin({ kind: "decision", finding: id }, opener)
            }
            t={t}
          />
        )
      ) : (
        <>
          <PanelFeedback>
            {isUnknownVersion ? (
              <Notice
                status="warning"
                action={{
                  label: t("version.newest"),
                  onClick: review.showNewest,
                  isPending: reading.loading,
                }}
              >
                {t("version.missing")}
              </Notice>
            ) : (
              <SnapshotStatus
                snapshot={reading}
                failed={t("review.failed")}
                explain={refusalText}
                remedy={remedy}
                t={t}
              />
            )}
            {feedback}
            {unquoted && <Notice status="warning">{t("quote.failed")}</Notice>}
          </PanelFeedback>
          {!links.has(reference) && links.reading.value && pull && (
            <Notice
              action={{
                label: t("list.add"),
                onClick: () => void links.add(reference),
                isPending: links.command.running,
                disabled: links.command.busy,
              }}
            >
              {t("list.unlisted")}
            </Notice>
          )}
          {forward && (
            <Notice
              action={{
                label: forward.label,
                onClick: forward.onClick,
                isPending: forward.isPending,
                disabled: forward.disabled,
              }}
            >
              {forward.text}
            </Notice>
          )}
          <About pull={pull} reference={reference} selected={selected} t={t}>
            {work && selected && (
              <Switch
                checked={work.following}
                disabled={command.busy}
                onCheckedChange={(follow) =>
                  send({ revision: selected.id, follow })
                }
              >
                {t("follow")}
              </Switch>
            )}
          </About>
          {work?.followError && (
            <Notice status="warning">{t("follow.failed")}</Notice>
          )}
          {work && !selected && (
            <EmptyState
              icon={GitPullRequest}
              title={t("start.title")}
              sub={t("start.hint")}
              action={
                <Button
                  variant="primary"
                  isPending={isInspecting}
                  disabled={command.busy}
                  onClick={inspect}
                >
                  {t("start")}
                </Button>
              }
            />
          )}
          {work && selected && (
            <>
              <EarlierFindings
                work={work}
                selected={selected}
                busy={command.busy}
                onDecide={({ id }, opener) =>
                  begin({ kind: "decision", finding: id }, opener)
                }
                onQuote={quote}
                t={t}
              />
              <Findings
                draft={
                  place.draft &&
                  (!isCurrent || place.draft.text) && (
                    <FindingDraft
                      key={selected.id}
                      place={place}
                      command={command}
                      onRecord={record}
                      resume={isCurrent ? () => onPart("changes") : undefined}
                      t={t}
                    />
                  )
                }
                work={work}
                selected={selected}
                busy={command.busy}
                onRecord={(opener) => begin({ kind: "finding" }, opener)}
                onShow={
                  isCurrent
                    ? ({ id }) => {
                        place.show(id);
                        onPart("changes");
                      }
                    : undefined
                }
                onDecide={({ id }, opener) =>
                  begin({ kind: "decision", finding: id }, opener)
                }
                onQuote={quote}
                t={t}
              />
              <Checks work={work} selected={selected} locale={locale} t={t} />
              <Discussion
                work={work}
                description={!isCurrent && t("publish.current")}
                actions={
                  <Button
                    variant="tertiary"
                    size="sm"
                    disabled={
                      !isCurrent &&
                      publication.draft?.commit !== selected.headSha &&
                      !publication.command.unanswered
                    }
                    focusableWhenDisabled
                    onClick={(event) =>
                      begin({ kind: "comment" }, event.currentTarget)
                    }
                  >
                    {t(publication.draft ? "publish.resume" : "publish")}
                  </Button>
                }
                feedback={
                  publication.address !== undefined && (
                    <Notice
                      ref={published}
                      status="success"
                      action={{
                        label: t("github.open"),
                        href: publication.address,
                      }}
                    >
                      {t("published")}
                    </Notice>
                  )
                }
                onQuote={quote}
                locale={locale}
                t={t}
              />
            </>
          )}
        </>
      )}
      <DialogPresence>
        {task && work && selected && (
          <TaskDialog
            task={task}
            work={work}
            selected={selected}
            review={review}
            publication={publication}
            onRecord={(finding) => record(finding, () => end(task))}
            onDecided={() => {
              setSaid(t("decide.saved"));
              end(task);
            }}
            remedy={remedy}
            finalFocus={finalFocus}
            onClose={() => {
              command.leave();
              end(task);
            }}
            t={t}
          />
        )}
      </DialogPresence>
    </>
  );
}
