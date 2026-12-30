import * as stylex from "@stylexjs/stylex";
import { motion } from "motion/react";
import { type ComponentProps, useState } from "react";
import { themeTransition } from "@flame/ui";
import { space } from "@flame/ui/tokens.stylex";
import { clsx } from "clsx";
import type { Message } from "@/features/agent/public/sessionView";
import { MessageBlock } from "./MessageBlock";
import type { UnitSeam } from "@/features/chat/message/application/renderUnitRhythm";
import { seamStep } from "@/features/chat/message/ui/messageStyles";
import { ReplyWait } from "./ReplyWait";
const styles = stylex.create({
  turn: { position: "relative" },
  next: { marginTop: space.s6 },
  response: { marginTop: space.s4 },
  halfResponse: { marginTop: space.s2 },
});

const sent = { initial: { y: 6 }, animate: { y: 0 }, transition: themeTransition.med };
// The message that opens a conversation has no scrolling list to carry it.
const opening = {
  initial: { opacity: 0, y: 48 },
  animate: { opacity: 1, y: 0 },
  transition: themeTransition.slow,
};

export function MessageTurn({
  isFirst,
  previous,
  next,
  seam,
  className,
  ...props
}: Omit<ComponentProps<typeof MessageBlock>, "room"> & {
  isFirst: boolean;
  previous?: Message;
  next?: Message;
  /** How far it stands from the row before, if it goes on from that. */
  seam?: UnitSeam;
  className?: string;
}) {
  const { message, runOwner } = props.row;
  // A row scrolled back into view mounts again, but only a message sent just now arrives.
  const [arrives] = useState(() => props.isLast && message.localId !== undefined);
  const respondsToPrompt =
    previous?.role === "user" &&
    message.role !== "user" &&
    message.runId !== null &&
    message.runId === previous.runId;
  const room =
    !isFirst && (seam ? seamStep[seam] : respondsToPrompt ? styles.response : styles.next);
  // Steps without a line of their own take their room along when they go behind it, and leave
  // what sets off the answer from a message in between.
  const foldsWhole = props.steps !== undefined && !props.steps.leads;
  const awaitsReply =
    message.role === "user" &&
    (runOwner.kind === "unassigned"
      ? !message.steer
      : props.isRunning && runOwner.status === "running") &&
    (!next ||
      (next.role === "assistant" &&
        next.runId === message.runId &&
        next.blocks.every(
          (block) => block.kind === "text" && block.status === "running" && !block.text,
        )));
  const taken = message.createdAt === undefined ? undefined : Date.parse(message.createdAt);
  // A message to a Run at work is read once the step before it is over.
  const readSince = message.steer && previous?.finishedAt;
  // A goal goes on by itself, so its next turn has no message to wait under.
  const awaitsNextTurn =
    message.role === "assistant" &&
    props.isLast &&
    props.isRunning &&
    runOwner.kind === "owned" &&
    runOwner.status === "finished";
  return (
    <motion.div
      {...(arrives ? (isFirst ? opening : sent) : {})}
      className={clsx(
        stylex.props(styles.turn, foldsWhole ? respondsToPrompt && styles.halfResponse : room)
          .className,
        className,
      )}
    >
      <MessageBlock
        {...props}
        room={foldsWhole ? (respondsToPrompt ? styles.halfResponse : room) : undefined}
      />
      {message.role === "user" && (
        <ReplyWait
          waiting={awaitsReply}
          opening={runOwner.kind === "unassigned"}
          since={taken && Math.max(taken, readSince ?? 0)}
          styles={styles.response}
        />
      )}
      {message.role === "assistant" && <ReplyWait waiting={awaitsNextTurn} styles={styles.next} />}
    </motion.div>
  );
}
