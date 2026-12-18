import * as stylex from "@stylexjs/stylex";
import { ReadingList, type ReadingListHandle } from "@flame/ui";
import {
  memo,
  useEffect,
  useMemo,
  useState,
  type ComponentProps,
  type ReactNode,
  type Ref,
} from "react";
import { type TranscriptRow } from "@/features/agent/public/conversation";
import { type Message } from "@/features/agent/public/sessionView";
import { useAgentSessionSummary } from "@/features/agent/public/session";
import { dayKey, formatDay } from "@/lib/i18n/relativeTime";
import { useT } from "@/lib/i18n/index";
import { TranscriptMark } from "@/ui/index";
import { space } from "@flame/ui/tokens.stylex";
import { type BlockCtx } from "@/features/chat/message/ui/blockContext";
import { MessageTurn } from "@/features/chat/message/ui/MessageTurn";
import { readingColumn as rc } from "@/features/chat/message/ui/readingColumn";
import { TurnErrorBoundary } from "@/features/chat/message/ui/TurnErrorBoundary";
import { ToolPathRoot, useStandaloneToolResult } from "@/features/chat/public/tools/rendering";
import { resultsByMessage } from "@/features/chat/message/application/turnResults";
import { TranscriptStreams } from "./markdown/MarkdownMessage";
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
  onFollowChange?(list: ReadingListHandle, atEnd: boolean): void;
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
  const dayBreaks = transcriptDayBreaks(rows);
  // Text already present when opening a transcript is a snapshot, even during a run.
  const [streams] = useState(() => {
    const initial = new Map<string, StreamPacer>();
    for (const row of rows) {
      for (const block of row.message.blocks) {
        if (block.kind === "text" && block.status === "running" && block.itemId)
          initial.set(block.itemId, new StreamPacer(block.text, true));
      }
    }
    return initial;
  });
  useEffect(() => {
    // An offscreen row can finish without mounting its final text reader.
    if (!isRunning) streams.clear();
  }, [isRunning, streams]);
  return (
    <TranscriptStreams value={streams}>
      <ToolPathRoot value={workspacePath}>
        <ReadingList
          role="group"
          ref={listRef}
          className={className}
          data={rows}
          keyExtractor={(row) => row.message.id}
          label={t("chat.conversation")}
          header={header}
          footer={footer}
          renderAll={renderAll}
          trackScrollEdges
          initialEndLayoutReady={initialEndLayoutReady}
          maintainScrollAtEndThreshold={maintainScrollAtEndThreshold}
          onFollowChange={onFollowChange}
          renderItem={(row, index) => (
            <TurnErrorBoundary key={row.message.id} resetKey={row.message.id}>
              <TranscriptTurn
                row={row}
                ctx={ctx}
                sessionId={sessionId}
                isLast={index === rows.length - 1}
                isRunning={isRunning}
                standaloneToolResult={standaloneToolResult}
                turnResults={results?.get(row.message.id)}
                previous={rows[index - 1]?.message}
                next={rows[index + 1]?.message}
                opensDay={dayBreaks[index] ?? false}
              />
            </TurnErrorBoundary>
          )}
        />
      </ToolPathRoot>
    </TranscriptStreams>
  );
}
