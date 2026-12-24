import * as stylex from "@stylexjs/stylex";
import { useState } from "react";
import type { Citation } from "@flame/runtime-client/wire";
import { AgentActivityDisclosure } from "@/ui/agent/index";
import { useT } from "@/lib/i18n/index";
import { vocab } from "@flame/ui";
import { color, face, leading, space, type as typeStep } from "@flame/ui/tokens.stylex";

const cs = stylex.create({
  list: {
    display: "flex",
    flexDirection: "column",
    gap: space.s3,
    maxWidth: "640px",
    margin: 0,
    padding: 0,
    paddingTop: space.s1,
    paddingBottom: space.s0_5,
    listStyle: "none",
  },
  item: { display: "flex", flexDirection: "column", gap: space.s0_5, minWidth: 0 },
  title: { lineHeight: leading.body, color: color.foreground, overflowWrap: "anywhere" },
  target: { lineHeight: leading.body, overflowWrap: "anywhere" },
  quote: { whiteSpace: "pre-wrap", overflowWrap: "anywhere", lineHeight: leading.prose },
});

const name = (citation: Citation) => citation.title || citation.source.value;

// The protocol attributes sources to the whole answer block, so they gather once at its end.
// Targets stay text: the source kind is provider-defined and does not say what can be opened.
export function Citations({ citations }: { citations: readonly Citation[] }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const single = citations.length === 1 ? citations[0] : undefined;
  const detailed = citations.some((citation) => citation.quote || citation.title);
  if (citations.length === 0) return null;

  const label = single ? name(single) : t("message.sources", { count: citations.length });

  return (
    <AgentActivityDisclosure
      data-message-reference=""
      icon="quote"
      shell="line"
      label={label}
      fullText={label}
      preview={single ? undefined : citations.map(name).join(" · ")}
      open={open}
      onOpenChange={setOpen}
    >
      {single && !detailed ? undefined : (
        <ul {...stylex.props(cs.list)}>
          {citations.map((citation, index) => (
            <li key={index} data-copyable="" {...stylex.props(cs.item)}>
              {!single && <div {...stylex.props(cs.title, typeStep.uiSm)}>{name(citation)}</div>}
              {citation.title && (
                <div {...stylex.props(cs.target, face.mono, typeStep.uiXs, vocab.muted)}>
                  {citation.source.value}
                </div>
              )}
              {citation.quote && (
                <div {...stylex.props(cs.quote, typeStep.uiSm, vocab.soft)}>{citation.quote}</div>
              )}
            </li>
          ))}
        </ul>
      )}
    </AgentActivityDisclosure>
  );
}
