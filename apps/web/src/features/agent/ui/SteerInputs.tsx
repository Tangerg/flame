import * as stylex from "@stylexjs/stylex";
import { AnimatePresence } from "motion/react";
import { NoticeTray, vocab } from "@flame/ui";
import { radius, space, type as typeStep } from "@flame/ui/tokens.stylex";
import { useAgentDependencies } from "@/features/agent/application/agentContext";
import { steerInputFeedback } from "@/features/agent/application/view/steerInputFeedback";
import { useActiveSessionId } from "@/features/agent/public/session";
import { messageRowKey } from "@/features/agent/public/sessionView";
import { SteerInputStatus } from "./SteerInputStatus";
import { Icon } from "@/ui/index";

const NARROW = "@container (max-width: 448px)";

const si = stylex.create({
  place: { containerType: "inline-size" },
  row: {
    display: "grid",
    gridTemplateColumns: {
      default: "auto minmax(0, 1fr) fit-content(60%)",
      [NARROW]: "auto minmax(0, 1fr)",
    },
    alignItems: "center",
    columnGap: space.s2,
    rowGap: space.s1,
    minHeight: "max(calc(var(--spacing) * 6), var(--control-target-min))",
    paddingInline: space.s3,
    paddingBlock: { default: space.s1, "@media (max-height: 27rem)": space.s0_5 },
  },
  input: { display: "flex", alignItems: "center", gap: space.s1_5 },
  status: {
    display: "flex",
    alignItems: "center",
    flexWrap: "wrap",
    minWidth: 0,
    gap: space.s2,
    gridColumn: { default: "auto", [NARROW]: 2 },
  },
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
          <div {...stylex.props(si.place)}>
            <div role="status" {...stylex.props(si.row, typeStep.uiMd)}>
              <Icon
                name="arrow-up"
                size="md"
                className={stylex.props(vocab.hold, vocab.muted).className}
              />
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
                    block.kind === "text"
                      ? block.text
                      : block.kind === "reference" || block.kind === "attachment"
                        ? block.label
                        : "";
                  return text ? (
                    <span key={index} {...stylex.props(vocab.truncate)}>
                      {text}
                    </span>
                  ) : null;
                })}
              </span>
              <div {...stylex.props(si.status)}>
                <SteerInputStatus
                  feedback={steerInputFeedback(message)}
                  messageId={message.id}
                  reason={message.steer?.reason}
                />
              </div>
            </div>
          </div>
        </NoticeTray.Fold>
      ))}
    </AnimatePresence>
  );
}
