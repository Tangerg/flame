import { useRef, useState } from "react";
import {
  CommandStatus,
  KeptStateNotice,
  type Translate,
} from "@flame/component-sdk";
import { isErrorType } from "@flame/runtime-client";
import {
  FormDialog,
  FormField,
  FormRow,
  Input,
  Markdown,
  Notice,
  QuantityField,
  SegmentedControl,
  TextArea,
  TextEditorDialog,
  type FormDialogProps,
} from "@flame/ui";
import type { Change, Disposition, Finding, Version, Work } from "./operations";
import { shortCommit } from "./references";
import { refusalCode, refusalText } from "./refusals";
import type { Command } from "./useCommand";
import type { Publication } from "./usePublication";
import type { ReviewState } from "./useReview";

export type NewFinding = NonNullable<Change["finding"]>;

/** As much as a finding or the reason of a decision holds. */
const MAX_TEXT = 2048;

function textProblem(text: string, missing: string, t: Translate) {
  if (!text.trim()) return missing;
  if (text.trim().length > MAX_TEXT) return t("text.long", { count: MAX_TEXT });
}

interface DialogProps {
  command: Command;
  finalFocus: FormDialogProps["finalFocus"];
  onClose(): void;
  t: Translate;
}

const running = ({ command, finalFocus, onClose, t }: DialogProps) => ({
  open: true,
  feedback: <CommandStatus command={command} explain={refusalText} t={t} />,
  cancelLabel: t("common.cancel"),
  isPending: command.running,
  disabled: command.busy,
  finalFocus,
  onClose,
});

const SIDES = ["RIGHT", "LEFT"] as const;

function FindingDialog({
  onRecord,
  ...dialog
}: DialogProps & { onRecord(finding: NewFinding): void }) {
  const { t } = dialog;
  const [path, setPath] = useState("");
  const [line, setLine] = useState<number | null>(null);
  const [side, setSide] = useState<NewFinding["side"]>("RIGHT");
  const [summary, setSummary] = useState("");
  const [sent, setSent] = useState(false);
  const problem = textProblem(summary, t("finding.text.missing"), t);
  return (
    <FormDialog
      {...running(dialog)}
      title={t("finding.record")}
      submitLabel={t("finding.record")}
      onSubmit={() => {
        setSent(true);
        if (path.trim() && line !== null && !problem)
          onRecord({ path: path.trim(), side, line, summary: summary.trim() });
      }}
    >
      <FormField
        label={t("finding.path")}
        error={sent && !path.trim() ? t("finding.path.missing") : undefined}
      >
        <Input
          value={path}
          placeholder="src/index.ts"
          autoCapitalize="none"
          autoCorrect="off"
          spellCheck={false}
          onChange={({ target }) => setPath(target.value)}
        />
      </FormField>
      <FormRow>
        <QuantityField
          label={t("finding.line")}
          error={sent && line === null ? t("finding.line.missing") : undefined}
          invalidMessage={t("finding.line.invalid")}
          value={line}
          min={1}
          decreaseLabel={t("finding.line.previous")}
          increaseLabel={t("finding.line.next")}
          onValueChange={setLine}
        />
        <FormField label={t("finding.side")}>
          <SegmentedControl value={side} onValueChange={setSide}>
            {SIDES.map((value) => (
              <SegmentedControl.Item key={value} value={value}>
                {t(`side.${value}`)}
              </SegmentedControl.Item>
            ))}
          </SegmentedControl>
        </FormField>
      </FormRow>
      <FormField label={t("finding.text")} error={sent ? problem : undefined}>
        <TextArea
          rows={3}
          value={summary}
          onChange={({ target }) => setSummary(target.value)}
        />
      </FormField>
    </FormDialog>
  );
}

const CHOICES: readonly Disposition[] = ["accepted", "deferred"];
const RECHECK_CHOICES: readonly Disposition[] = [
  "accepted",
  "resolved",
  "deferred",
];

function DecisionDialog({
  finding: { path, line, summary, decisions },
  isRecheck,
  onDecide,
  ...dialog
}: DialogProps & {
  /** With the decisions on the version it is decided for. */
  finding: Finding;
  isRecheck: boolean;
  onDecide(disposition: Disposition, reason: string): void;
}) {
  const { t } = dialog;
  const [disposition, setDisposition] = useState<Disposition>(
    decisions.at(-1)?.disposition ?? "accepted",
  );
  const [reason, setReason] = useState("");
  const [sent, setSent] = useState(false);
  const problem = textProblem(reason, t("decide.reason.missing"), t);
  const word = (value: Disposition) =>
    `choice.${isRecheck && value === "accepted" ? "remains" : value}`;
  return (
    <FormDialog
      {...running(dialog)}
      title={t("decide.title")}
      description={`${path}:${line}`}
      submitLabel={t("common.save")}
      onSubmit={() => {
        setSent(true);
        if (!problem) onDecide(disposition, reason.trim());
      }}
    >
      <Markdown size="sm" breaks>
        {summary}
      </Markdown>
      <FormField
        label={t("decide.choice")}
        hint={t(`${word(disposition)}.hint`)}
      >
        <SegmentedControl value={disposition} onValueChange={setDisposition}>
          {(isRecheck ? RECHECK_CHOICES : CHOICES).map((value) => (
            <SegmentedControl.Item key={value} value={value}>
              {t(word(value))}
            </SegmentedControl.Item>
          ))}
        </SegmentedControl>
      </FormField>
      <FormField label={t("decide.reason")} error={sent ? problem : undefined}>
        <TextArea
          rows={3}
          value={reason}
          onChange={({ target }) => setReason(target.value)}
        />
      </FormField>
    </FormDialog>
  );
}

function CommentDialog({
  publication: { draft, issue, current, edit, publish, unconfirmed },
  commit,
  url,
  ...dialog
}: DialogProps & {
  publication: Publication;
  commit: string;
  /** The pull request on GitHub. */
  url: string;
}) {
  const { command, t } = dialog;
  const [sent, setSent] = useState(false);
  const input = useRef<HTMLTextAreaElement>(null);
  const text = draft?.text ?? "";
  const conflict = refusalCode(command.error) === "conflict";
  const stale = conflict || !current;
  const older = draft && !stale && draft.commit !== current;
  const description = stale
    ? t("publish.moved")
    : older
      ? t("publish.from", {
          commit: shortCommit(draft.commit),
          current: shortCommit(current),
        })
      : t("publish.description", { commit: shortCommit(commit) });
  const showWarning =
    unconfirmed &&
    !command.unanswered &&
    (command.error === undefined ||
      conflict ||
      isErrorType(command.error, "outcome_unknown"));
  const warning = [
    conflict && t("publish.moved"),
    showWarning && t("publish.unconfirmed"),
  ]
    .filter(Boolean)
    .join(" ");
  return (
    <TextEditorDialog
      {...running(dialog)}
      title={t("publish")}
      inputRef={input}
      description={conflict ? undefined : description}
      disabled={command.busy || stale || older}
      cancelLabel={t("common.close")}
      secondaryAction={
        older
          ? {
              label: t("publish.move"),
              disabled: command.busy,
              onClick() {
                edit(text, current);
                input.current?.focus();
              },
            }
          : undefined
      }
      feedback={
        <>
          <KeptStateNotice issues={[issue]} t={t} />
          {warning ? (
            <Notice
              status="warning"
              action={
                showWarning ? { label: t("github.open"), href: url } : undefined
              }
            >
              {warning}
            </Notice>
          ) : (
            <CommandStatus command={command} explain={refusalText} t={t} />
          )}
        </>
      }
      submitLabel={t(unconfirmed ? "publish.again" : "publish.confirm")}
      value={text}
      onValueChange={(text) => {
        setSent(false);
        edit(text, draft?.commit ?? commit);
      }}
      error={sent && !text.trim() ? t("publish.missing") : undefined}
      onSubmit={() => {
        setSent(true);
        publish();
      }}
    />
  );
}

/** What the reader is about to do with the review. */
export type Task =
  | { kind: "finding" }
  | { kind: "decision"; finding: string }
  | { kind: "comment" };

export function TaskDialog({
  task,
  work,
  selected,
  review: { command, send },
  publication,
  onRecord,
  onDecided,
  ...dialog
}: {
  task: Task;
  work: Work;
  selected: Version;
  review: ReviewState;
  publication: Publication;
  onRecord(finding: NewFinding): void;
  onDecided(): void;
  finalFocus: FormDialogProps["finalFocus"];
  onClose(): void;
  t: Translate;
}) {
  if (task.kind === "finding")
    return <FindingDialog {...dialog} command={command} onRecord={onRecord} />;
  if (task.kind === "comment")
    return (
      <CommentDialog
        {...dialog}
        command={publication.command}
        publication={publication}
        commit={selected.headSha}
        url={work.url}
      />
    );
  const own = work.findings.find(({ id }) => id === task.finding);
  const earlier = work.needsRecheck.find(({ id }) => id === task.finding);
  const result = selected.recheck?.findings.find(
    ({ finding }) => finding === task.finding,
  );
  const finding =
    own ?? (earlier && { ...earlier, decisions: result?.decisions ?? [] });
  return (
    finding && (
      <DecisionDialog
        {...dialog}
        command={command}
        finding={finding}
        isRecheck={!own}
        onDecide={(disposition, reason) => {
          const decision = { finding: finding.id, disposition, reason };
          void send({ revision: selected.id, decision }, onDecided);
        }}
      />
    )
  );
}
