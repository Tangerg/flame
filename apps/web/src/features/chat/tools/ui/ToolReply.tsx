import * as stylex from "@stylexjs/stylex";
import {
  CodeFrame,
  ScrollFrame,
  scrollReaderWithForeignSelection,
  selectAllInReader,
} from "@flame/ui";
import { space } from "@flame/ui/tokens.stylex";
import { MarkdownMessage } from "@/features/chat/message/ui/markdown/MarkdownMessage";
import { resultFrame } from "@/features/chat/tools/ui/resultFrame";
import { useT } from "@/lib/i18n/index";

const styles = stylex.create({
  text: { paddingInline: space.s4, paddingBlock: space.s3 },
});

/** What a subagent answered, or what it was asked while there is no answer. */
export function ToolReply({ text }: { text: string }) {
  const t = useT();
  return (
    <CodeFrame styles={resultFrame.size}>
      <ScrollFrame
        role="region"
        aria-label={t("toolInspector.result")}
        tabIndex={0}
        onKeyDown={(event) => {
          selectAllInReader(event);
          scrollReaderWithForeignSelection(event, "both", "nearest");
        }}
        {...stylex.props(styles.text)}
      >
        <MarkdownMessage text={text} status="complete" />
      </ScrollFrame>
    </CodeFrame>
  );
}
