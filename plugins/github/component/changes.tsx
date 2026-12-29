import {
  useCallback,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
  type RefObject,
} from "react";
import type { Translate } from "@flame/component-sdk";
import {
  EmptyState,
  Notice,
  PanelCenter,
  RecordButton,
  RecordExcerpt,
  RecordMeta,
  RecordSummary,
  ReviewBody,
  ReviewLoading,
  ReviewNote,
  ReviewNoteEditor,
  type DiffLineRange,
  type ReviewFile,
  useReviewView,
  type ReviewReader,
} from "@flame/ui";
import { FileDiff } from "@flame/icons/react";
import { layout, space } from "@flame/ui/tokens.stylex";
import type { NewFinding } from "./dialogs";
import { decisionWord } from "./findings";
import type { useFindingDraft } from "./useFindingDraft";
import type { ChangedFile, Finding } from "./operations";
import { gitPatch, showsLine } from "./patch";
import type { Command } from "./useCommand";

const WRITING = "writing";

export function useReadingPlace(
  writing: ReturnType<typeof useFindingDraft>,
  reader: RefObject<ReviewReader | null>,
) {
  const view = useReviewView({ reader });
  const { focusNote } = view;
  const [wanted, setWanted] = useState<string>();
  const show = useCallback(
    (finding: string) => {
      focusNote(finding);
      setWanted(finding);
    },
    [focusNote],
  );
  return { view, ...writing, wanted, setWanted, show };
}

export type ReadingPlace = ReturnType<typeof useReadingPlace>;

/** What a file was called on the side a finding is about. */
const nameOn = (
  { path, previousPath }: Pick<ChangedFile, "path" | "previousPath">,
  side: Finding["side"],
) => (side === "LEFT" ? (previousPath ?? path) : path);

const lineOf = ({ side, line }: Finding): DiffLineRange => ({
  side: side === "LEFT" ? "before" : "after",
  start: Number(line),
  end: Number(line),
});

function statusOf(
  { status, patch, previousPath, changes }: ChangedFile,
  t: Translate,
) {
  if (!patch && Number(changes) > 0) return t("file.large");
  if (status === "added") return t("common.file.added");
  if (status === "removed") return t("common.file.deleted");
  if (!patch && !previousPath) return t("file.noText");
}

export function useReviewFiles(
  changed: readonly ChangedFile[] | undefined,
  findings: readonly Finding[],
  { draft }: ReadingPlace,
  t: Translate,
) {
  const writing = draft?.subject;
  return useMemo(
    () =>
      changed?.map((file): ReviewFile => {
        const { path, previousPath, status, additions, deletions } = file;
        const patch = gitPatch(file);
        const notes = findings
          .filter((finding) => finding.path === nameOn(file, finding.side))
          .map((finding) => {
            const lines = lineOf(finding);
            const shown =
              patch !== undefined && showsLine(patch, lines.side, lines.end);
            return { id: finding.id, lines: shown ? lines : undefined };
          });
        return {
          path,
          patch,
          onlySide:
            status === "removed"
              ? "before"
              : status === "added"
                ? "after"
                : undefined,
          collapsed: status === "removed" && writing?.path !== path,
          // The viewer tells notes apart by their number. The first one stays the
          // same field, whatever is found meanwhile.
          notes:
            writing?.path === path &&
            patch &&
            showsLine(patch, writing.lines.side, writing.lines.end)
              ? [{ id: WRITING, lines: writing.lines }, ...notes]
              : notes,
          status: statusOf(file, t),
          added: Number(additions),
          removed: Number(deletions),
          previous: previousPath
            ? { path: previousPath, label: t("common.file.renamed") }
            : undefined,
        };
      }) ?? [],
    [changed, findings, writing, t],
  );
}

interface DraftProps {
  place: ReadingPlace;
  command: Command;
  onRecord(
    finding: NewFinding,
    then: (id: string | undefined) => void,
    onUnknown: (key: string) => void,
  ): void;
  t: Translate;
}

export function FindingDraft({
  place: { draft, keep, view, show },
  command,
  onRecord,
  resume,
  inline,
  t,
}: DraftProps & { resume?(): void; inline?: boolean }) {
  if (!draft) return null;
  const { subject, text } = draft;
  const { lines } = subject;
  const side = lines.side === "before" ? "LEFT" : "RIGHT";
  const path = nameOn(subject, side);
  const detail = (
    <RecordMeta>
      <span>{t("state.draft")}</span>
      <span>
        {path}:{lines.end}
      </span>
      {side === "LEFT" && <span>{t("side.LEFT")}</span>}
    </RecordMeta>
  );
  if (resume) {
    return (
      <RecordButton
        onClick={() => {
          show(WRITING);
          resume();
        }}
      >
        <RecordSummary
          title={<RecordExcerpt>{text}</RecordExcerpt>}
          description={detail}
          size="sm"
        />
      </RecordButton>
    );
  }
  return (
    <ReviewNoteEditor
      key={`${path} ${side} ${lines.end}`}
      detail={!inline && detail}
      text={text}
      labels={{
        field: t("finding.text"),
        placeholder: t("finding.text.placeholder"),
        save: t("finding.record"),
        cancel: t("common.cancel"),
      }}
      isPending={command.running}
      disabled={command.busy}
      takesFocus={view.takesFocus(WRITING)}
      onTextChange={(text) => keep({ subject, text })}
      onSave={(summary) =>
        onRecord(
          { path, side, summary, line: lines.end },
          (id) => {
            view.focusNote(id);
            keep(undefined);
          },
          (pending) => keep({ ...draft, pending }),
        )
      }
      onCancel={() => {
        keep(undefined);
        view.reader.current?.focus();
      }}
    />
  );
}

export function Changes({
  changed,
  files,
  findings,
  place,
  limitReached,
  feedback,
  command,
  onRecord,
  onDecide,
  t,
}: {
  changed: readonly ChangedFile[] | undefined;
  files: readonly ReviewFile[];
  findings: readonly Finding[];
  limitReached: boolean;
  /** What is said above the files. */
  feedback: ReactNode;
  onDecide(finding: Finding, opener: HTMLElement): void;
} & DraftProps) {
  const { view, draft, keep, wanted, setWanted } = place;
  const { reader, fold, focusNote, isCollapsed } = view;
  const writing = draft?.subject;
  const editor = { place, command, onRecord, t };
  const [missing, setMissing] = useState<string>();

  useEffect(() => {
    if (wanted === undefined || !changed) return;
    const noted = files.flatMap(({ notes = [], ...file }) =>
      notes
        .filter(({ id }) => id === wanted)
        .map(({ lines }) => ({ file, lines })),
    )[0];
    // Its lines have no place until the file is open.
    if (noted && isCollapsed(noted.file)) return fold(noted.file.path, false);
    setWanted(undefined);
    if (noted) {
      reader.current?.reveal(noted.file.path, noted.lines);
    } else {
      setMissing(findings.find(({ id }) => id === wanted)?.path);
    }
  }, [wanted, changed, files, findings, fold, setWanted, reader, isCollapsed]);

  const writeAbout = useCallback(
    (path: string, lines: DiffLineRange) => {
      // What is being written moves along to another line.
      focusNote(WRITING);
      const previousPath = changed?.find(
        (file) => file.path === path,
      )?.previousPath;
      keep({ subject: { path, previousPath, lines }, text: draft?.text ?? "" });
    },
    [focusNote, changed, keep, draft],
  );
  const comment = useMemo(
    () => ({ label: t("finding.record"), select: writeAbout }),
    [t, writeAbout],
  );

  function renderNote(id: string) {
    if (id === WRITING) return <FindingDraft {...editor} inline />;
    const finding = findings.find((finding) => finding.id === id);
    if (!finding) return null;
    const decision = finding.decisions.at(-1);
    const isInPlace = files.some(({ notes }) =>
      notes?.some((note) => note.id === id && note.lines),
    );
    return (
      <ReviewNote
        key={id}
        detail={
          [
            !isInPlace && t("finding.atLine", { line: String(finding.line) }),
            decision && t(decisionWord(decision, false)),
          ]
            .filter(Boolean)
            .join(" · ") || undefined
        }
        takesFocus={view.takesFocus(id)}
        onEdit={(note) => onDecide(finding, note)}
      >
        {finding.summary}
      </ReviewNote>
    );
  }

  let body;
  if (!changed) {
    body = <ReviewLoading label={t("common.loading")} />;
  } else if (files.length === 0) {
    body = <Alone title={t("changes.empty")} />;
  } else {
    body = (
      <ReviewBody
        view={view}
        label={t("part.changes")}
        files={files}
        renderNote={renderNote}
        subject={writing}
        comment={comment}
      />
    );
  }
  return (
    <>
      <Above>
        {feedback}
        {writing &&
          changed &&
          !files.some((file) => file.notes?.[0]?.id === WRITING) && (
            <FindingDraft {...editor} />
          )}
        {missing && <Notice>{t("changes.notAmong", { path: missing })}</Notice>}
        {limitReached && <Notice>{t("changes.limit")}</Notice>}
      </Above>
      {body}
    </>
  );
}

/** Notices over a page that fills the panel up to its edges. */
export const Above = ({ children }: { children: ReactNode }) => (
  <div
    style={{
      display: "grid",
      flexShrink: 0,
      gap: space.s2,
      paddingInline: layout.edgeGutter,
    }}
  >
    {children}
    {/* The gap before this keeps the last notice clear of the page. */}
    <span />
  </div>
);

/** What stands in the place of the files. */
export const Alone = ({
  title,
  action,
}: {
  title: string;
  action?: ReactNode;
}) => (
  <PanelCenter role="status">
    <EmptyState icon={FileDiff} title={title} action={action} />
  </PanelCenter>
);
