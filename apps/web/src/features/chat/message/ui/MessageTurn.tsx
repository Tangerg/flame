import * as stylex from "@stylexjs/stylex";
import { motion } from "motion/react";
import { type ComponentProps } from "react";
import { space } from "@flame/ui/tokens.stylex";
import { clsx } from "clsx";
import { useMotion } from "@/lib/motion";
import { type Message } from "@/features/agent/public/sessionView";
import { MessageBlock } from "@/features/chat/message/ui/MessageBlock";
import { finalAnswerFollows } from "@/features/chat/message/application/messageBlockModel";
const styles = stylex.create({
  turn: { position: "relative" },
  next: { marginTop: space.s6 },
  continuation: { marginTop: space.s2 },
  answer: { marginTop: space.s3 },
});

export function MessageTurn({
  previous,
  next,
  className,
  ...props
}: Omit<ComponentProps<typeof MessageBlock>, "answerFollows"> & {
  previous?: Message;
  next?: Message;
  className?: string;
}) {
  const { enterUp } = useMotion();
  const { message } = props.row;
  const continuation =
    previous &&
    message.phase !== "finalAnswer" &&
    previous.role === message.role &&
    previous.runId === message.runId;
  const followsCommentary = previous && finalAnswerFollows(previous, message);
  return (
    <motion.div
      {...enterUp}
      className={clsx(
        stylex.props(
          styles.turn,
          previous && styles.next,
          continuation && styles.continuation,
          followsCommentary && styles.answer,
        ).className,
        className,
      )}
    >
      <MessageBlock {...props} answerFollows={finalAnswerFollows(message, next)} />
    </motion.div>
  );
}
