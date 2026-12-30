import * as stylex from "@stylexjs/stylex";
import { ReadingList, type ReadingListHandle, type ReadingPlace } from "@flame/ui";
import {
  memo,
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ComponentProps,
  type ReactNode,
  type Ref,
} from "react";
import { type TranscriptRow } from "@/features/agent/public/conversation";
import { messageRowKey, type Message } from "@/features/agent/public/sessionView";
import { useAgentSessionSummary } from "@/features/agent/public/session";
import { useComposer } from "@/features/composer/public/composer";
import { dayKey, formatDay } from "@/lib/i18n/relativeTime";
import { useT } from "@/lib/i18n/index";
import { TranscriptMark } from "@/ui/index";
import { space } from "@flame/ui/tokens.stylex";
import { type BlockCtx } from "@/features/chat/message/ui/blockContext";
import { messageStyles } from "@/features/chat/message/ui/messageStyles";
import { MessageTurn } from "@/features/chat/message/ui/MessageTurn";
import { readingColumn as rc } from "@/features/chat/message/ui/readingColumn";
import { TurnErrorBoundary } from "@/features/chat/message/ui/TurnErrorBoundary";
import {
  type StandaloneToolResultFor,
  ToolPathRoot,
  useStandaloneToolResult,
} from "@/features/chat/public/tools/rendering";
import { changesByMessage, type TurnChange } from "@/features/chat/message/application/turnChanges";
import { markdownStreamId } from "./markdown/MarkdownMessage";
import type { UnitSeam } from "@/features/chat/message/application/renderUnitRhythm";
import { foldsSteps, rowSeam, type RowSteps } from "./BlockRenderer";
import { SearchableSteps, TranscriptReaders } from "./TranscriptReaders";
import { type StepFolds, useStepFolds } from "./useStepFolds";
import { StreamPacer } from "@/ui/atoms/stream-reveal";

const styles = stylex.create({ dayPad: { paddingBlock: space.s1 } });

interface Props {
  className?: string;
  rows: readonly TranscriptRow[];
  ctx: BlockCtx;
  sessionId: string;
  isRunning: boolean;
  listRef?: Ref<ReadingListHandle>;
  header?: ReactNode;
  footer?: ReactNode;
  renderAll?: boolean;
  initialEndLayoutReady?: boolean;
  initialPlace?: ReadingPlace;
  maintainScrollAtEndThreshold?: number;
  /** Other rows may still come before the first one, which stands apart from them already. */
  isContinued?: boolean;
  onStartReached?(): void;
  onFollowChange?(list: ReadingListHandle, atEnd: boolean | undefined): void;
}

function DaySeparator({ createdAt }: { createdAt?: string }) {
  useT();
  const label = formatDay(createdAt);
  if (!label) return null;
  return (
    <div {...stylex.props(rc.box, rc.gutter, styles.dayPad)}>
      <TranscriptMark>{label}</TranscriptMark>
    </div>
  );
}

const dayKeyByMessage = new WeakMap<Message, string | null>();

function turnDayKey(message: Message): string | null {
  const cached = dayKeyByMessage.get(message);
  if (cached !== undefined) return cached;
  const key = dayKey(message.createdAt);
  dayKeyByMessage.set(message, key);
  return key;
}

function transcriptDayBreaks(rows: readonly TranscriptRow[]): readonly boolean[] {
  let previousDay: string | null = null;
  return rows.map((row) => {
    const currentDay = turnDayKey(row.message);
    const opensDay = currentDay !== null && previousDay !== null && currentDay !== previousDay;
    if (currentDay !== null) previousDay = currentDay;
    return opensDay;
  });
}

interface TranscriptItem {
  row: TranscriptRow;
  previous?: Message;
  next?: Message;
  seam?: UnitSeam;
  isFirst: boolean;
  isLast: boolean;
  opensDay: boolean;
  /** Goes once a message above it that is being changed is sent. */
  replaced: boolean;
  changes?: readonly TurnChange[];
  steps?: RowSteps;
}

const itemKey = (item: TranscriptItem) => messageRowKey(item.row.message);

const isText = ({ row }: TranscriptItem) =>
  row.message.role === "assistant" && row.message.blocks.every(({ kind }) => kind === "text");

function sameChanges(a: readonly TurnChange[] = [], b: readonly TurnChange[] = []): boolean {
  return (
    a.length === b.length &&
    a.every((change, index) => {
      const other = b[index]!;
      return (
        change.path === other.path &&
        change.from === other.from &&
        change.status === other.status &&
        change.revised === other.revised &&
        change.added === other.added &&
        change.removed === other.removed &&
        change.patches.length === other.patches.length &&
        change.patches.every(({ patch, excerpt, revised }, i) => {
          const step = other.patches[i]!;
          return patch === step.patch && excerpt === step.excerpt && revised === step.revised;
        })
      );
    })
  );
}

function sameSteps(a: RowSteps | undefined, b: RowSteps | undefined): boolean {
  return (
    a === b || (!!a && !!b && a.leads === b.leads && a.open === b.open && a.reveal === b.reveal)
  );
}

// The list re-renders and re-measures every row whose item changed, so a streamed
// delta must leave the items of untouched rows as they were.
const itemByRow = new WeakMap<TranscriptRow, TranscriptItem>();

function transcriptItems(
  rows: readonly TranscriptRow[],
  changes: ReadonlyMap<string, readonly TurnChange[]> | undefined,
  edited: readonly string[],
  folds: StepFolds,
  standaloneToolResult: StandaloneToolResultFor,
  isContinued: boolean,
): TranscriptItem[] {
  const dayBreaks = transcriptDayBreaks(rows);
  const led = new Set<string>();
  const stepsOf = (row: TranscriptRow): RowSteps | undefined => {
    const { runId } = row.message;
    if (row.answeredInMs === undefined || runId === null) return undefined;
    const open = folds.isOpen(runId);
    if (open === undefined) return undefined;
    const leads = !led.has(runId) && foldsSteps(row, standaloneToolResult);
    if (leads) led.add(runId);
    const reveal = folds.revealed === runId;
    return { leads, open: open || reveal, reveal };
  };
  const isEdited = (row: TranscriptRow) => edited.includes(row.message.id);
  const firstEdited = edited.length > 0 ? rows.findIndex(isEdited) : -1;
  return rows.map((row, index) => {
    const item: TranscriptItem = {
      row,
      previous: rows[index - 1]?.message,
      next: rows[index + 1]?.message,
      seam: rowSeam(rows[index - 1], row, standaloneToolResult),
      isFirst: index === 0 && !isContinued,
      isLast: index === rows.length - 1,
      opensDay: dayBreaks[index] ?? false,
      replaced: firstEdited >= 0 && index > firstEdited && !isEdited(row),
      changes: changes?.get(row.message.id),
      steps: stepsOf(row),
    };
    const kept = itemByRow.get(row);
    if (
      kept &&
      kept.previous === item.previous &&
      kept.next === item.next &&
      kept.seam === item.seam &&
      kept.isFirst === item.isFirst &&
      kept.isLast === item.isLast &&
      kept.opensDay === item.opensDay &&
      kept.replaced === item.replaced &&
      sameChanges(kept.changes, item.changes) &&
      sameSteps(kept.steps, item.steps)
    ) {
      return kept;
    }
    itemByRow.set(row, item);
    return item;
  });
}

const TranscriptTurn = memo(function TranscriptTurn({
  opensDay,
  replaced,
  ...props
}: Omit<ComponentProps<typeof MessageTurn>, "className"> & {
  opensDay: boolean;
  replaced: boolean;
}) {
  return (
    <div {...stylex.props(messageStyles.replaceable, replaced && messageStyles.replaced)}>
      {opensDay && <DaySeparator createdAt={props.row.message.createdAt} />}
      <MessageTurn
        {...props}
        className={stylex.props(rc.box, rc.gutter, rc.messageTextStart).className}
      />
    </div>
  );
});

// Mounted readers have already received this text in their layout effects.
// An offscreen reader should open at the latest snapshot, without replaying
// the output that arrived while it was outside the list's window.
function snapshotStreams(rows: readonly TranscriptRow[], streams = new Map<string, StreamPacer>()) {
  for (const row of rows) {
    if (row.runOwner.kind === "owned" && row.runOwner.status === "finished") continue;
    for (const block of row.message.blocks) {
      if (block.kind !== "text" || block.status !== "running") continue;
      const id = markdownStreamId(block.itemId, block.assistant);
      if (id && streams.get(id)?.receivedText !== block.text)
        streams.set(id, new StreamPacer(block.text, true));
    }
  }
  return streams;
}

export function MessageTranscript({
  className,
  rows,
  ctx,
  sessionId,
  isRunning,
  listRef,
  header,
  footer,
  renderAll,
  initialEndLayoutReady,
  initialPlace,
  maintainScrollAtEndThreshold,
  isContinued = false,
  onStartReached,
  onFollowChange,
}: Props) {
  const t = useT();
  const standaloneToolResult = useStandaloneToolResult();
  const { data: session } = useAgentSessionSummary(sessionId);
  const workspacePath = session?.workspace.path;
  const changes = useMemo(
    () => (ctx.childRunId === undefined ? changesByMessage(rows, workspacePath) : undefined),
    [ctx.childRunId, rows, workspacePath],
  );
  const edited = useComposer().messageDrafts.useEditedMessages(sessionId);
  const list = useRef<ReadingListHandle | null>(null);
  const folds = useStepFolds(rows, list, ctx);
  const items = useMemo(
    () => transcriptItems(rows, changes, edited, folds, standaloneToolResult, isContinued),
    [rows, changes, edited, folds, standaloneToolResult, isContinued],
  );
  const renderItem = useCallback(
    (item: TranscriptItem) => (
      <TurnErrorBoundary key={itemKey(item)} resetKey={itemKey(item)}>
        <TranscriptTurn
          row={item.row}
          ctx={ctx}
          sessionId={sessionId}
          isFirst={item.isFirst}
          isLast={item.isLast}
          isRunning={isRunning}
          standaloneToolResult={standaloneToolResult}
          changes={item.changes}
          steps={item.steps}
          onStepsOpenChange={folds.setOpen}
          previous={item.previous}
          next={item.next}
          seam={item.seam}
          opensDay={item.opensDay}
          replaced={item.replaced}
        />
      </TurnErrorBoundary>
    ),
    [ctx, sessionId, isRunning, standaloneToolResult, folds.setOpen],
  );
  const [streams] = useState(() => snapshotStreams(rows));
  useEffect(() => {
    // An offscreen row can finish without mounting its final text reader.
    if (isRunning) snapshotStreams(rows, streams);
    else streams.clear();
  }, [isRunning, rows, streams]);
  const readers = useMemo(
    () => ({ streams, fences: new Map<string, object>(), expandedPrompts: new Set<string>() }),
    [sessionId, session?.historyId, streams],
  );
  const followChanged = useCallback(
    (reader: ReadingListHandle, atEnd: boolean | undefined) => {
      list.current = reader;
      onFollowChange?.(reader, atEnd);
    },
    [onFollowChange],
  );
  return (
    <TranscriptReaders value={readers}>
      <SearchableSteps value={renderAll ?? false}>
        <ToolPathRoot value={workspacePath}>
          <ReadingList
            role="group"
            ref={listRef}
            className={className}
            data={items}
            keyExtractor={itemKey}
            label={t("chat.conversation")}
            header={header}
            footer={footer}
            renderAll={renderAll}
            trackScrollEdges
            initialEndLayoutReady={initialEndLayoutReady}
            initialPlace={initialPlace}
            maintainScrollAtEndThreshold={maintainScrollAtEndThreshold}
            onStartReached={onStartReached}
            onFollowChange={followChanged}
            isOwn={({ row }) => row.runOwner.kind === "unassigned"}
            keepsStart={isRunning ? isText : undefined}
            keepsPlace
            renderItem={renderItem}
          />
        </ToolPathRoot>
      </SearchableSteps>
    </TranscriptReaders>
  );
}
