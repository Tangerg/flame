import * as stylex from "@stylexjs/stylex";
import { AgentStatusPill } from "@/ui/agent/index";
import { businessMessages as messages } from "./businessMessages";
import { foundationStyles as styles } from "./foundationStyles";
import { businessVariant, statusTones, statusVariants } from "./businessVariants";
import { localize, type LabExampleProps } from "./story";

export function StatusExample({ variant, locale }: LabExampleProps) {
  const selected = businessVariant(statusVariants, variant);
  return (
    <div {...stylex.props(styles.row)}>
      {selected.longLabel ? (
        <AgentStatusPill tone="waiting">
          {localize(messages.samples.longStatus, locale)}
        </AgentStatusPill>
      ) : (
        statusTones.map((tone) => (
          <AgentStatusPill key={tone} tone={tone}>
            {localize(messages.samples.status[tone], locale)}
          </AgentStatusPill>
        ))
      )}
    </div>
  );
}
