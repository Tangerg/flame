import * as stylex from "@stylexjs/stylex";
import { CodeFrame, DiffBody, DiffStat, FileIcon, ReviewPath, vocab } from "@flame/ui";
import { font, layout, space, type as typeStep } from "@flame/ui/tokens.stylex";
import { type FileChange } from "@/features/agent/public/messagePresentation";
import { resultFrame } from "@/features/chat/tools/ui/resultFrame";
import { useT } from "@/lib/i18n/index";

const styles = stylex.create({
  files: { display: "grid", gridTemplateColumns: "minmax(0, 1fr)", gap: layout.contentGap },
  heading: {
    display: "flex",
    flexShrink: 0,
    alignItems: "center",
    gap: space.s2,
    paddingInline: space.s3,
    paddingBlock: space.s2,
    fontFamily: font.sans,
  },
});

/** The lines a call changed. One file is named by the row that holds it. */
export function ToolFileChanges({ changes }: { changes: readonly FileChange[] }) {
  const t = useT();
  return (
    <div {...stylex.props(styles.files)}>
      {changes.map(({ path, from, patch, excerpt, added, removed }) => (
        <CodeFrame key={path} bounded styles={resultFrame.size}>
          {changes.length > 1 && (
            <div {...stylex.props(styles.heading, typeStep.uiMd)}>
              <FileIcon path={path} size="md" {...stylex.props(vocab.muted, vocab.hold)} />
              <ReviewPath
                path={path}
                previous={from ? { path: from, label: t("fileChange.renamedFrom") } : undefined}
              />
              <DiffStat added={added} removed={removed} styles={typeStep.uiSm} />
            </div>
          )}
          {patch && <DiffBody patch={patch} layout="unified" label={path} excerpt={excerpt} />}
        </CodeFrame>
      ))}
    </div>
  );
}
