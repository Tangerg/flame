import * as stylex from "@stylexjs/stylex";
import { motion } from "motion/react";
import { type ComponentProps } from "react";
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
  const { enterUp } = useMotion();
  const { message } = props.row;
  const respondsToPrompt =
    previous?.role === "user" &&
    message.role === "assistant" &&
    message.runId !== null &&
    message.runId === previous.runId;
  const continuation =
    previous &&
    message.phase !== "finalAnswer" &&
    previous.role === message.role &&
    previous.runId === message.runId;
  const followsCommentary = previous && finalAnswerFollows(previous, message);
  const waiting =
    message.role === "user" &&
    !message.steer &&
    props.isRunning &&
    props.row.runOwner.kind === "owned" &&
    props.row.runOwner.status === "running" &&
    (!next ||
      (next.role === "assistant" &&
        next.runId === message.runId &&
        next.blocks.every(
          (block) => block.kind === "text" && block.status === "running" && !block.text,
        )));
  return (
    <motion.div
      {...(message.role === "assistant" && message.blocks[0]?.kind === "text" ? {} : enterUp)}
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
      {message.role === "user" && <ReplyWait waiting={waiting} />}
      {turnResults && message.runId && (
        <TurnResultsDisclosure
          results={turnResults}
          runId={message.runId}
          sessionId={props.sessionId}
        />
      )}
    </motion.div>
  );
}
