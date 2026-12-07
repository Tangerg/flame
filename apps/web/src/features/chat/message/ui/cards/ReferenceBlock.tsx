import * as stylex from "@stylexjs/stylex";
import { useState } from "react";
import { AgentActivityDisclosure } from "@/ui/agent/index";
import { iconGlyph } from "@/ui/icons/index";
import { Disclosure, RecordSummary } from "@flame/ui";
import { face, leading, type as typeStep } from "@flame/ui/tokens.stylex";
import { ViewReferenceBody } from "@/features/workspace/public/ViewReferenceBody";
const rb = stylex.create({
  text: {
    maxWidth: "640px",
    whiteSpace: "pre-wrap",
    overflowWrap: "anywhere",
    textAlign: "start",
    lineHeight: leading.prose,
  },
});

export function ReferenceBlock({
  label,
  text,
  record,
}: {
  label: string;
  text: string;
  record?: boolean;
}) {
  const [open, setOpen] = useState(false);
  const content = stylex.props(rb.text, face.mono, typeStep.code);
  if (record) {
    return (
      <Disclosure
        variant="row"
        title={<RecordSummary icon={iconGlyph("crosshair")} title={<bdi>{label}</bdi>} size="sm" />}
      >
        <div {...content}>
          <ViewReferenceBody text={text} />
        </div>
      </Disclosure>
    );
  }
  return (
    <AgentActivityDisclosure
      data-message-reference=""
      icon="crosshair"
      shell="line"
      label={label}
      revealClippedLabel
      open={open}
      onOpenChange={setOpen}
      contentClassName={content.className}
    >
      <ViewReferenceBody text={text} />
    </AgentActivityDisclosure>
  );
}
