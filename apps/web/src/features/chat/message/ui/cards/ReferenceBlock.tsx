import * as stylex from "@stylexjs/stylex";
import { useState } from "react";
import { AgentActivityDisclosure } from "@/ui/agent/index";
import { iconGlyph } from "@/ui/icons/index";
import { Disclosure, RecordSummary, ListRow } from "@flame/ui";
import { face, leading, type as typeStep } from "@flame/ui/tokens.stylex";
import { ReferenceBody, useReferencePresentation } from "@/features/composer/public/ReferenceBody";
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
  const reference = useReferencePresentation(text);
  const content = stylex.props(rb.text, face.mono, typeStep.code);
  if (record) {
    return (
      <ListRow>
        <Disclosure>
          <Disclosure.Heading>
            <Disclosure.Trigger>
              <RecordSummary
                icon={iconGlyph(reference.icon)}
                title={<bdi>{label}</bdi>}
                size="sm"
              />
              <Disclosure.Indicator />
            </Disclosure.Trigger>
          </Disclosure.Heading>
          <Disclosure.Content>
            <Disclosure.Body>
              <div {...content}>
                <ReferenceBody reference={reference} />
              </div>
            </Disclosure.Body>
          </Disclosure.Content>
        </Disclosure>
      </ListRow>
    );
  }
  return (
    <AgentActivityDisclosure
      data-message-reference=""
      icon={reference.icon}
      shell="line"
      label={label}
      revealClippedLabel
      open={open}
      onOpenChange={setOpen}
      contentClassName={content.className}
    >
      <ReferenceBody reference={reference} />
    </AgentActivityDisclosure>
  );
}
