import * as stylex from "@stylexjs/stylex";
import { type ReactElement, type ReactNode, useRef } from "react";
import { type AgentSessionSummary } from "@/features/agent/public/session";
import { SessionActionsMenu } from "@/features/navigation/public/SessionActionsMenu";
import { basename } from "@/lib/path";
import { Icon } from "@/ui/index";
import { useWorkspaceFolders } from "@/features/workspace/public/queries";
import { Tooltip, useClampedText, vocab } from "@flame/ui";
import { color, face, space, type as typeStep, weight } from "@flame/ui/tokens.stylex";
const si = stylex.create({
  header: {
    display: "flex",
    flex: 1,
    minWidth: 0,
    "--session-context-max": {
      default: "min(36%, 20rem)",
      "@container conversation (width < 740px)": "min(20%, 6.5rem)",
    },
    flexDirection: { default: "row", "@container conversation (max-width: 640px)": "column" },
    alignItems: { default: "center", "@container conversation (max-width: 640px)": "stretch" },
    gap: { default: space.s3, "@container conversation (max-width: 640px)": 0 },
  },
  identity: {
    display: "flex",
    minWidth: 0,
    // Reserve the context area while idle so a run cannot move the title's menu.
    maxWidth: {
      default: `min(36rem, calc(100% - var(--session-context-max) - ${space.s3}))`,
      "@container conversation (max-width: 640px)": "100%",
    },
    alignItems: "center",
    gap: space.s2,
  },
  context: {
    display: { default: "flex", ":empty": "none" },
    alignItems: "center",
    gap: space.s3,
    minWidth: 0,
    maxWidth: {
      default: "var(--session-context-max)",
      "@container conversation (max-width: 640px)": "100%",
    },
    marginInlineStart: { default: "auto", "@container conversation (max-width: 640px)": 0 },
  },
  workspace: {
    display: { default: "inline-flex", "@container conversation (width < 740px)": "none" },
    alignItems: "center",
    gap: space.s1_5,
    minWidth: 0,
    maxWidth: "160px",
    color: color.fgMuted,
  },
  path: {
    maxWidth: "280px",
    whiteSpace: "pre-wrap",
    overflowWrap: "anywhere",
  },
  title: {
    margin: 0,
    minWidth: 0,
    display: { default: "block", "@container conversation (max-width: 480px)": "-webkit-box" },
    WebkitBoxOrient: "vertical",
    WebkitLineClamp: { default: null, "@container conversation (max-width: 480px)": 2 },
    overflow: "hidden",
    overflowWrap: "anywhere",
    textOverflow: "ellipsis",
    whiteSpace: { default: "nowrap", "@container conversation (max-width: 480px)": "normal" },
    fontWeight: weight.medium,
    color: color.fg,
  },
});

interface Props {
  session?: AgentSessionSummary;
  title: string;
  detail?: ReactNode;
}

export function SessionIdentity({ session, title, detail }: Props): ReactElement {
  const { data: folders } = useWorkspaceFolders();
  const workspacePath = session?.workspace.path;
  const workspaceName = workspacePath
    ? (folders?.find((folder) => folder.id === workspacePath)?.name ??
      basename(workspacePath))
    : undefined;
  const workspaceHint = workspacePath && (
    <span dir="ltr" {...stylex.props(si.path, face.mono)}>
      {workspacePath}
    </span>
  );
  const header = (more?: ReactElement) => (
    <div {...stylex.props(si.header)}>
      <div {...stylex.props(si.identity)}>
        <SessionHeading title={title} />
        {more}
      </div>
      <div {...stylex.props(si.context)}>
        {detail}
        {workspacePath && (
          <Tooltip
            label={workspacePath !== workspaceName ? workspaceHint : undefined}
            side="bottom"
          >
            <span {...stylex.props(si.workspace, typeStep.uiSm)}>
              <Icon name="folder" size="sm" {...stylex.props(vocab.hold)} />
              <span dir="auto" {...stylex.props(vocab.truncate)}>
                {workspaceName}
              </span>
            </span>
          </Tooltip>
        )}
      </div>
    </div>
  );

  if (!session) return header();
  // A different Session retires both open menus and unfinished dialogs.
  return (
    <SessionActionsMenu
      key={session.id}
      session={{ ...session, workspacePath: session.workspace.path }}
      renderTarget={header}
    />
  );
}

function SessionHeading({ title }: { title: string }) {
  const heading = useRef<HTMLHeadingElement>(null);
  const clipped = useClampedText(heading, title);
  return (
    <Tooltip label={title} disabled={!clipped} side="bottom">
      <h1 ref={heading} dir="auto" {...stylex.props(si.title, typeStep.uiMd)}>
        {title}
      </h1>
    </Tooltip>
  );
}
