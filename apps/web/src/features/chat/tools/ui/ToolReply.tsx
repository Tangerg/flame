import * as stylex from "@stylexjs/stylex";
import { CodeFrame, ReadingBlock } from "@flame/ui";
import { space } from "@flame/ui/tokens.stylex";
import { MarkdownMessage } from "@/features/chat/message/ui/markdown/MarkdownMessage";
import { useT } from "@/lib/i18n/index";

const styles = stylex.create({
  text: { paddingInline: space.s4, paddingBlock: space.s3 },
});

/** What a subagent answered, or what it was asked while there is no answer. */
export function ToolReply({ text }: { text: string }) {
  const t = useT();
  return (
    <CodeFrame>
      <ReadingBlock label={t("toolInspector.result")} focusMode="always">
        <div {...stylex.props(styles.text)}>
          <MarkdownMessage scale="record" text={text} status="complete" />
        </div>
      </ReadingBlock>
    </CodeFrame>
  );
}
