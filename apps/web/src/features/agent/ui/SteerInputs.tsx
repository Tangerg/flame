import * as stylex from "@stylexjs/stylex";
import { AnimatePresence } from "motion/react";
import { NoticeTray, vocab } from "@flame/ui";
import { layout, radius, space, type as typeStep } from "@flame/ui/tokens.stylex";
import { useAgentDependencies } from "@/features/agent/application/agentContext";
import { steerInputFeedback } from "@/features/agent/application/view/steerInputFeedback";
import { writtenText } from "@/features/agent/public/contentBlock";
import { useActiveSessionId } from "@/features/agent/public/session";
import { messageRowKey } from "@/features/agent/public/sessionView";
import { SteerInputStatus } from "./SteerInputStatus";
import { lowWindow } from "@/ui/agent/shell.stylex";
import { Icon } from "@/ui/icons/index";

const si = stylex.create({
  row: {
    display: "flex",
    alignItems: "center",
    gap: space.s2,
    minHeight: layout.controlHeightXs,
    paddingInline: space.s3,
    paddingBlock: { default: space.s1, [lowWindow.media]: space.s0_5 },
  },
  // The status goes below once it would leave too little of the words.
  body: {
    display: "flex",
    flex: 1,
    flexWrap: "wrap",
    alignItems: "center",
    columnGap: space.s2,
    rowGap: space.s1,
  },
  input: { display: "flex", flex: "1 1 10rem", alignItems: "center", gap: space.s1_5 },
  image: { blockSize: "18px", inlineSize: "auto", borderRadius: radius.sm },
});

/**
 * Accepted input waits here until the Runtime reports it entered model context;
 * from then on it is a user message in the transcript.
 */
export function SteerInputs() {
  const sessionId = useActiveSessionId();
  const inputs = useAgentDependencies().view.useSteerInputs();
  return (
    <AnimatePresence key={sessionId} initial={false}>
      {inputs.map((message) => (
        <NoticeTray.Fold key={messageRowKey(message)}>
          <div role="status" {...stylex.props(si.row, typeStep.uiMd)}>
            <Icon
              name="arrow-up"
              size="md"
              className={stylex.props(vocab.hold, vocab.muted).className}
            />
            <div {...stylex.props(si.body, vocab.min)}>
              <span {...stylex.props(si.input, vocab.min)}>
                {message.blocks.map((block, index) => {
                  if (block.kind === "image") {
                    return (
                      <img
                        key={index}
                        alt=""
                        src={`data:${block.mime};base64,${block.data}`}
                        {...stylex.props(si.image, vocab.hold)}
                      />
                    );
                  }
                  const text =
                    block.kind === "reference" || block.kind === "attachment"
                      ? block.label
                      : writtenText(block);
                  return text ? (
                    <span key={index} {...stylex.props(vocab.truncate)}>
                      {text}
                    </span>
                  ) : null;
                })}
              </span>
              <SteerInputStatus
                feedback={steerInputFeedback(message)}
                messageId={message.id}
                reason={message.steer?.reason}
              />
            </div>
          </div>
        </NoticeTray.Fold>
      ))}
    </AnimatePresence>
  );
}
