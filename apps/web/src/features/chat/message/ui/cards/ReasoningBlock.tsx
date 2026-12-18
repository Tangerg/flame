import * as stylex from "@stylexjs/stylex";
import { type BlockStatus } from "@/features/agent/public/contentBlock";
import { useState } from "react";
import { MarkdownMessage } from "@/features/chat/message/ui/markdown/MarkdownMessage";
import { Loader } from "@/ui/index";
import { ReadingList } from "@flame/ui";
import { AgentActivityDisclosure } from "@/ui/agent/index";
import { useT } from "@/lib/i18n/index";
import { durationText } from "@/lib/format";
import { useElapsedMillis } from "@/lib/useElapsedMillis";
import { space, type as typeStep } from "@flame/ui/tokens.stylex";
import { messageStyles as ms } from "@/features/chat/message/ui/messageStyles";

const rb = stylex.create({
  aside: {
    display: "flex",
    minHeight: 0,
    maxHeight: "var(--reading-frame-height, none)",
    flexDirection: "column",
    paddingTop: space.s3,
    paddingBottom: space.s1_5,
  },
});

interface Props {
  text: string;
  status: BlockStatus;
  startedAt: string;
}

const GIST_LIMIT = 240;

// Settled thoughts read as their first line, so a run of them does not repeat one label.
function reasoningGist(text: string): string | undefined {
  for (const line of text.slice(0, 2048).split("\n")) {
    const gist = line
      .replace(/^\s*(?:#{1,6}|[-*+>]|\d+[.)])\s+/, "")
      .replace(/\*\*|__|`/g, "")
      .trim();
    if (gist) return gist.slice(0, GIST_LIMIT);
  }
  return undefined;
}

function ThinkingElapsed({ startedAt }: { startedAt: string }) {
  const t = useT();
  const start = Date.parse(startedAt);
  const elapsed = useElapsedMillis(Number.isNaN(start) ? null : start);
  return elapsed >= 1000 ? durationText(t, start, start + elapsed) : null;
}

export function ReasoningBlock({ text, status, startedAt }: Props) {
  const t = useT();
  const streaming = status === "running";
  const [isOpen, setOpen] = useState(false);

  const label = streaming
    ? t("reasoning.thinking")
    : status === "incomplete"
      ? t("reasoning.interrupted")
      : t("reasoning.thought");

  return (
    <AgentActivityDisclosure
      icon="brain"
      shell="line"
      ink="dim"
      label={streaming ? <Loader text={label} /> : label}
      detail={streaming ? undefined : reasoningGist(text)}
      trailing={streaming ? <ThinkingElapsed startedAt={startedAt} /> : undefined}
      open={isOpen}
      onOpenChange={setOpen}
      contentClassName={stylex.props(rb.aside).className}
    >
      <ReadingList
        role="group"
        fitContent
        className="reading-focus-edge"
        data={[text]}
        keyExtractor={() => "reasoning"}
        label={t("reasoning.text")}
        style={{ maxHeight: "min(15rem, 40vh)", flex: "0 1 auto" }}
        renderItem={() => (
          <div data-slot="reasoning-text" {...stylex.props(ms.quote, typeStep.uiMd)}>
            <MarkdownMessage text={text} streaming={streaming} />
          </div>
        )}
      />
    </AgentActivityDisclosure>
  );
}
