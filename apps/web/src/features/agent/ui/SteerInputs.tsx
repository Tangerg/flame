import * as stylex from "@stylexjs/stylex";
import { vocab } from "@flame/ui";
import { radius, space, type as typeStep } from "@flame/ui/tokens.stylex";
import { useAgentDependencies } from "@/features/agent/application/agentContext";
import { steerInputFeedback } from "@/features/agent/application/view/steerInputFeedback";
import { SteerInputStatus } from "@/features/agent/ui/SteerInputStatus";
import { AgentComposerTray } from "@/ui/agent/index";
import { Icon } from "@/ui/index";

const si = stylex.create({
  list: { display: "flex", flexDirection: "column", paddingBlock: space.s1 },
  row: {
    display: "grid",
    gridTemplateColumns: {
      default: "auto minmax(0, 1fr) fit-content(60%)",
      "@container conversation (max-width: 480px)": "auto minmax(0, 1fr)",
    },
    alignItems: "center",
    columnGap: space.s2,
    rowGap: space.s1,
    minHeight: "max(calc(var(--spacing) * 6), var(--control-target-min))",
    paddingInline: space.s3,
    paddingBlock: {
      default: 0,
      "@container conversation (max-width: 480px)": {
        default: space.s1,
        "@container (max-height: 24rem)": space.s0_5,
      },
    },
  },
  input: { display: "flex", alignItems: "center", gap: space.s1_5 },
  status: {
    display: "flex",
    alignItems: "center",
    flexWrap: "wrap",
    minWidth: 0,
    gap: space.s2,
    gridColumn: { default: "auto", "@container conversation (max-width: 480px)": 2 },
  },
  image: { blockSize: "18px", inlineSize: "auto", borderRadius: radius.sm },
});

// Accepted input waits here until the Runtime reports it entered model context;
// from then on it is a user message in the transcript.
export function SteerInputs() {
  const inputs = useAgentDependencies().view.useSteerInputs();
  if (inputs.length === 0) return null;
  return (
    <AgentComposerTray>
      <div {...stylex.props(si.list)}>
        {inputs.map((message) => (
          <div key={message.id} role="status" {...stylex.props(si.row, typeStep.uiSm)}>
            <Icon
              name="arrow-up"
              size="sm"
              className={stylex.props(vocab.hold, vocab.muted).className}
            />
            <span {...stylex.props(si.input, vocab.min)}>
              {message.blocks.map((block, index) => {
                if (block.kind === "image")
                  return (
                    <img
                      key={index}
                      alt=""
                      src={`data:${block.mime};base64,${block.data}`}
                      {...stylex.props(si.image, vocab.hold)}
                    />
                  );
                const text =
                  block.kind === "text"
                    ? block.text
                    : block.kind === "reference"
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
              <SteerInputStatus feedback={steerInputFeedback(message)} messageId={message.id} />
            </div>
          </div>
        ))}
      </div>
    </AgentComposerTray>
  );
}
