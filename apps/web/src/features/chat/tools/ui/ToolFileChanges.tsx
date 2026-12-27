import * as stylex from "@stylexjs/stylex";
import {
  ButtonPrimitive,
  CodeFrame,
  DiffBody,
  DiffFileTooltip,
  Disclosure,
  FileIcon,
  ReviewCounts,
  ReviewPath,
  vocab,
} from "@flame/ui";
import { edge, motion, space, surface, type as typeStep } from "@flame/ui/tokens.stylex";
import { reviewFileName, type FileChange } from "@/features/agent/public/messagePresentation";
import { resultFrame } from "@/features/chat/tools/ui/resultFrame";
import { useToolPathRoot } from "@/features/chat/tools/ui/toolPathRoot";
import { useT } from "@/lib/i18n/index";

const styles = stylex.create({
  file: {
    minWidth: 0,
    borderBlockStartWidth: { default: 0, ":not(:first-child)": edge.control },
    borderBlockStartStyle: "solid",
    borderBlockStartColor: surface.border,
  },
  heading: {
    display: "flex",
    alignItems: "center",
    width: "100%",
    minWidth: 0,
    gap: space.s2,
    paddingInline: space.s3,
    paddingBlock: space.s2,
  },
  toggle: {
    textAlign: "start",
    backgroundColor: { default: "transparent", ":hover": surface.hover },
    transitionProperty: "background-color",
    transitionDuration: motion.color,
    transitionTimingFunction: motion.easeState,
  },
  diff: { display: "flex", flexDirection: "column", minWidth: 0, minHeight: 0 },
});

function FileSection({ change }: { change: FileChange }) {
  const t = useT();
  const { patch, added, removed, excerpt } = change;
  const file = reviewFileName(t, change, useToolPathRoot());
  const { path } = file;
  const label = (
    <>
      <FileIcon path={path} size="md" {...stylex.props(vocab.muted, vocab.hold)} />
      <ReviewPath {...file} />
      <ReviewCounts path={path} added={added} removed={removed} />
    </>
  );

  // A rename can have no changed lines. It still belongs beside the other files.
  if (!patch)
    return (
      <DiffFileTooltip file={file}>
        <div {...stylex.props(styles.file, styles.heading, typeStep.uiMd)}>{label}</div>
      </DiffFileTooltip>
    );

  return (
    <Disclosure defaultOpen className={stylex.props(styles.file).className}>
      <Disclosure.Heading>
        <DiffFileTooltip file={file}>
          <Disclosure.Trigger
            render={<ButtonPrimitive />}
            type="button"
            data-focus-inset=""
            className={stylex.props(styles.heading, styles.toggle, typeStep.uiMd).className}
          >
            {label}
            <Disclosure.Indicator />
          </Disclosure.Trigger>
        </DiffFileTooltip>
      </Disclosure.Heading>
      <Disclosure.Content>
        <div {...stylex.props(styles.diff, typeStep.code, resultFrame.size)}>
          <DiffBody patch={patch} layout="unified" label={path} excerpt={excerpt} />
        </div>
      </Disclosure.Content>
    </Disclosure>
  );
}

export function ToolFileChanges({ changes }: { changes: readonly FileChange[] }) {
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
      {changes.map((change) => (
        <FileSection key={change.path} change={change} />
      ))}
    </CodeFrame>
  );
}
