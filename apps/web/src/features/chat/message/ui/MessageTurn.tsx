import * as stylex from "@stylexjs/stylex";
import { motion } from "motion/react";
import { type ComponentProps, useState } from "react";
import { space } from "@flame/ui/tokens.stylex";
import { clsx } from "clsx";
import { useMotion } from "@/lib/motion";
import { type Message } from "@/features/agent/public/sessionView";
import { MessageBlock } from "@/features/chat/message/ui/MessageBlock";
import { finalAnswerFollows } from "@/features/chat/message/application/messageBlockModel";
import { type TurnResults } from "@/features/chat/message/application/turnResults";
import { TurnResultsDisclosure } from "@/features/chat/message/ui/TurnResultsDisclosure";
import { ReplyWait } from "./ReplyWait";
const styles = stylex.create({
  turn: { position: "relative" },
  next: { marginTop: space.s6 },
  response: { marginTop: space.s4 },
  continuation: { marginTop: space.s2 },
});

export function MessageTurn({
  previous,
  next,
  className,
  turnResults,
  ...props
}: Omit<ComponentProps<typeof MessageBlock>, "answerFollows"> & {
  previous?: Message;
  next?: Message;
  className?: string;
  turnResults?: TurnResults;
}) {
  const { enterUp, openingUp } = useMotion();
  const { message, runOwner } = props.row;
  // A row scrolled back into view mounts again, but only a message sent just now arrives.
  const [arrives] = useState(() => props.isLast && message.localId !== undefined);
  const respondsToPrompt =
    previous?.role === "user" &&
    message.role === "assistant" &&
    message.runId !== null &&
    message.runId === previous.runId;
  const continuation =
    previous &&
    message.phase !== "final" &&
    previous.role === message.role &&
    previous.runId === message.runId;
  const followsCommentary = previous && finalAnswerFollows(previous, message);
  const awaitsReply =
    message.role === "user" &&
    !message.steer &&
    (runOwner.kind === "unassigned" || (props.isRunning && runOwner.status === "running")) &&
    (!next ||
      (next.role === "assistant" &&
        next.runId === message.runId &&
        next.blocks.every(
          (block) => block.kind === "text" && block.status === "running" && !block.text,
        )));
  // A goal goes on by itself, so its next turn has no message to wait under.
  const awaitsNextTurn =
    message.role === "assistant" &&
    props.isLast &&
    props.isRunning &&
    runOwner.kind === "owned" &&
    runOwner.status === "finished";
  return (
    <motion.div
      {...(arrives ? (previous ? enterUp : openingUp) : {})}
      className={clsx(
        stylex.props(
          styles.turn,
          previous && styles.next,
          respondsToPrompt && styles.response,
          (continuation || followsCommentary) && styles.continuation,
        ).className,
        className,
      )}
    >
      <MessageBlock {...props} answerFollows={finalAnswerFollows(message, next)} />
      {message.role === "user" && <ReplyWait waiting={awaitsReply} styles={styles.response} />}
      {turnResults && message.runId && (
        <TurnResultsDisclosure
          results={turnResults}
          runId={message.runId}
          sessionId={props.sessionId}
        />
      )}
      {message.role === "assistant" && <ReplyWait waiting={awaitsNextTurn} styles={styles.next} />}
    </motion.div>
  );
}
