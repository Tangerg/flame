import * as stylex from "@stylexjs/stylex";
import { useState, type ReactNode } from "react";
import { vocab } from "@flame/ui";
import { color, leading, space, type as typeStep } from "@flame/ui/tokens.stylex";
import { type IconName } from "@/ui/index";
import { AgentActivityDisclosure } from "@/ui/agent/index";

const styles = stylex.create({
  label: { display: "block", minWidth: 0 },
  panel: { paddingTop: space.s1, paddingBottom: space.s0_5 },
  content: { display: "flex", flexDirection: "column", gap: space.s3 },
  answer: {
    whiteSpace: "pre-wrap",
    overflowWrap: "break-word",
    lineHeight: leading.body,
    color: color.foregroundFaint,
  },
});

/** A request that no longer waits: its end in words, and what was asked and answered inside. */
export function SettledRequest({
  icon,
  label,
  children,
}: {
  icon: IconName;
  label: string;
  children: ReactNode;
}) {
  const [open, setOpen] = useState(false);
  return (
    <AgentActivityDisclosure
      icon={icon}
      shell="line"
      open={open}
      onOpenChange={setOpen}
      label={<span {...stylex.props(styles.label, vocab.truncate, vocab.muted)}>{label}</span>}
      contentClassName={stylex.props(styles.panel).className}
    >
      <div {...stylex.props(styles.content)}>{children}</div>
    </AgentActivityDisclosure>
  );
}

export function SettledAnswer({ children }: { children: string }) {
  return (
    <div data-settled-answer="" {...stylex.props(styles.answer, typeStep.uiSm)}>
      {children}
    </div>
  );
}
