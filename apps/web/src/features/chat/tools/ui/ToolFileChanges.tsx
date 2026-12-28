import * as stylex from "@stylexjs/stylex";
import { CodeFrame, DiffBody } from "@flame/ui";
import { edge, surface, type as typeStep } from "@flame/ui/tokens.stylex";
import { reviewFileName, type FileChange } from "@/features/agent/public/messagePresentation";
import { resultFrame } from "@/features/chat/tools/ui/resultFrame";
import { useToolPathRoot } from "@/features/chat/tools/ui/toolPathRoot";
import { useT } from "@/lib/i18n/index";
import { AgentFileDisclosure, AgentFileRow } from "@/ui/agent/index";

const styles = stylex.create({
  file: {
    minWidth: 0,
    borderBlockStartWidth: { default: 0, ":not(:first-child)": edge.control },
    borderBlockStartStyle: "solid",
    borderBlockStartColor: surface.border,
  },
  diff: { display: "flex", flexDirection: "column", minWidth: 0, minHeight: 0 },
});

export function ToolFilePatch({
  path,
  patch,
  excerpt,
}: {
  path: string;
  patch: string;
  excerpt?: true;
}) {
  return (
    <div {...stylex.props(styles.diff, typeStep.code, resultFrame.size)}>
      <DiffBody patch={patch} layout="unified" label={path} excerpt={excerpt} />
    </div>
  );
}

export function ToolFileChanges({ changes }: { changes: readonly FileChange[] }) {
  const t = useT();
  const root = useToolPathRoot();
  const single = changes.length === 1 ? changes[0] : undefined;
  if (single?.patch)
    return (
      <CodeFrame bounded styles={resultFrame.size}>
        <DiffBody
          patch={single.patch}
          layout="unified"
          label={single.path}
          excerpt={single.excerpt}
        />
      </CodeFrame>
    );
  return (
    <CodeFrame>
      {changes.map((change) => {
        const { patch, added, removed, excerpt } = change;
        const file = { ...reviewFileName(t, change, root), added, removed };
        return (
          <div key={change.path} {...stylex.props(styles.file, typeStep.uiMd)}>
            {patch ? (
              <AgentFileDisclosure file={file} defaultOpen>
                <ToolFilePatch path={file.path} patch={patch} excerpt={excerpt} />
              </AgentFileDisclosure>
            ) : (
              <AgentFileRow file={file} />
            )}
          </div>
        );
      })}
    </CodeFrame>
  );
}
