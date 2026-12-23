import * as stylex from "@stylexjs/stylex";
import { ReadingList, type ReadingListHandle } from "@flame/ui";
import {
  memo,
  useCallback,
  useEffect,
  useMemo,
  useState,
  type ComponentProps,
  type ReactNode,
  type Ref,
} from "react";
import { type TranscriptRow } from "@/features/agent/public/conversation";
import { messageRowKey, type Message } from "@/features/agent/public/sessionView";
import { useAgentSessionSummary } from "@/features/agent/public/session";
import { useMotionScale } from "@/lib/appearance";
import { dayKey, formatDay } from "@/lib/i18n/relativeTime";
import { useT } from "@/lib/i18n/index";
import { TranscriptMark } from "@/ui/index";
import { space } from "@flame/ui/tokens.stylex";
import { type BlockCtx } from "@/features/chat/message/ui/blockContext";
import { MessageTurn } from "@/features/chat/message/ui/MessageTurn";
import { readingColumn as rc } from "@/features/chat/message/ui/readingColumn";
import { TurnErrorBoundary } from "@/features/chat/message/ui/TurnErrorBoundary";
import { ToolPathRoot, useStandaloneToolResult } from "@/features/chat/public/tools/rendering";
import {
  resultsByMessage,
  type TurnResults,
} from "@/features/chat/message/application/turnResults";
import { markdownStreamId, TranscriptReaders } from "./markdown/MarkdownMessage";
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
  maintainScrollAtEndThreshold?: number;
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
  isLast: boolean;
  opensDay: boolean;
  turnResults?: TurnResults;
}

const itemKey = (item: TranscriptItem) => messageRowKey(item.row.message);

function sameResults(a?: TurnResults, b?: TurnResults): boolean {
  if (a === b) return true;
  if (!a || !b) return false;
  return (
    a.outputs.length === b.outputs.length &&
    a.outputs.every(
      (output, index) =>
        output.tool === b.outputs[index]!.tool && output.renderer === b.outputs[index]!.renderer,
    ) &&
    a.activity.length === b.activity.length &&
    a.activity.every((tool, index) => tool === b.activity[index]) &&
    a.files.size === b.files.size &&
    [...a.files].every(([path, tool]) => b.files.get(path) === tool)
  );
}

// The list re-renders and re-measures every row whose item changed, so a streamed
// delta must leave the items of untouched rows as they were.
const itemByRow = new WeakMap<TranscriptRow, TranscriptItem>();

function transcriptItems(
  rows: readonly TranscriptRow[],
  results: ReadonlyMap<string, TurnResults> | undefined,
): TranscriptItem[] {
  const dayBreaks = transcriptDayBreaks(rows);
  return rows.map((row, index) => {
    const item: TranscriptItem = {
      row,
      previous: rows[index - 1]?.message,
      next: rows[index + 1]?.message,
      isLast: index === rows.length - 1,
      opensDay: dayBreaks[index] ?? false,
      turnResults: results?.get(row.message.id),
    };
    const kept = itemByRow.get(row);
    if (
      kept &&
      kept.previous === item.previous &&
      kept.next === item.next &&
      kept.isLast === item.isLast &&
      kept.opensDay === item.opensDay &&
      sameResults(kept.turnResults, item.turnResults)
    )
      return kept;
    itemByRow.set(row, item);
    return item;
  });
}

const TranscriptTurn = memo(function TranscriptTurn({
  opensDay,
  ...props
}: Omit<ComponentProps<typeof MessageTurn>, "className"> & { opensDay: boolean }) {
  return (
    <>
      {opensDay && <DaySeparator createdAt={props.row.message.createdAt} />}
      <MessageTurn
        {...props}
        className={stylex.props(rc.box, rc.gutter, rc.messageTextStart).className}
      />
    </>
  );
});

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
  maintainScrollAtEndThreshold,
  onFollowChange,
}: Props) {
  const t = useT();
  const motionScale = useMotionScale();
  const standaloneToolResult = useStandaloneToolResult();
  const { data: session } = useAgentSessionSummary(sessionId);
  const workspacePath = session?.workspace.path;
  const results = useMemo(
    () =>
      ctx.childRunId === undefined
        ? resultsByMessage(rows, standaloneToolResult, workspacePath)
        : undefined,
    [ctx.childRunId, rows, standaloneToolResult, workspacePath],
  );
  const items = useMemo(() => transcriptItems(rows, results), [rows, results]);
  const renderItem = useCallback(
    (item: TranscriptItem) => (
      <TurnErrorBoundary key={itemKey(item)} resetKey={itemKey(item)}>
        <TranscriptTurn
          row={item.row}
          ctx={ctx}
          sessionId={sessionId}
          isLast={item.isLast}
          isRunning={isRunning}
          standaloneToolResult={standaloneToolResult}
          turnResults={item.turnResults}
          previous={item.previous}
          next={item.next}
          opensDay={item.opensDay}
        />
      </TurnErrorBoundary>
    ),
    [ctx, sessionId, isRunning, standaloneToolResult],
  );
  // Text already present when opening a transcript is a snapshot, even during a run.
  const [streams] = useState(() => {
    const initial = new Map<string, StreamPacer>();
    for (const row of rows) {
      for (const block of row.message.blocks) {
        if (block.kind !== "text" || block.status !== "running") continue;
        const id = markdownStreamId(block.itemId, block.assistant);
        if (id) initial.set(id, new StreamPacer(block.text, true));
      }
    }
    return initial;
  });
  useEffect(() => {
    // An offscreen row can finish without mounting its final text reader.
    if (!isRunning) streams.clear();
  }, [isRunning, streams]);
  const readers = useMemo(
    () => ({ streams, fences: new Map<string, object>() }),
    [sessionId, session?.historyId, streams],
  );
  return (
    <TranscriptReaders value={readers}>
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
          maintainScrollAtEndThreshold={maintainScrollAtEndThreshold}
          onFollowChange={onFollowChange}
          arrival={({ row }) => {
            if (row.runOwner.kind !== "unassigned") return undefined;
            return motionScale > 0 ? "glide" : "jump";
          }}
          renderItem={renderItem}
        />
      </ToolPathRoot>
    </TranscriptReaders>
  );
}
