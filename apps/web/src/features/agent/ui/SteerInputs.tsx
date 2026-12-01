import { useAgentDependencies } from "@/features/agent/application/agentContext";
import { steerInputFeedback } from "@/features/agent/application/view/steerInputFeedback";
import { SteerInputStatus } from "@/features/agent/ui/SteerInputStatus";

export function SteerInputs() {
  const inputs = useAgentDependencies().view.useSteerInputs();
  return inputs.map((message) => (
    <div key={message.id} role="status">
      {message.blocks.map((block, index) => {
        if (block.kind === "text") return <span key={index}>{block.text}</span>;
        if (block.kind === "reference") return <span key={index}>{block.label}</span>;
        if (block.kind === "image")
          return (
            <img key={index} width={32} alt="" src={`data:${block.mime};base64,${block.data}`} />
          );
        return null;
      })}
      <SteerInputStatus feedback={steerInputFeedback(message)} messageId={message.id} />
    </div>
  ));
}
