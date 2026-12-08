import * as stylex from "@stylexjs/stylex";
import { type ReactElement, useRef } from "react";
import { type AgentSessionSummary } from "@/features/agent/public/session";
import { SessionActionsMenu } from "@/features/navigation/public/SessionActionsMenu";
import { Tooltip, useClampedText } from "@flame/ui";
import { color, space, type as typeStep, weight } from "@flame/ui/tokens.stylex";
const si = stylex.create({
  header: {
    display: "flex",
    flex: 1,
    minWidth: 0,
    alignItems: "center",
    gap: space.s2,
  },
  title: {
    margin: 0,
    minWidth: 0,
    maxWidth: "36rem",
    display: { default: "block", "@container conversation (max-width: 480px)": "-webkit-box" },
    WebkitBoxOrient: "vertical",
    WebkitLineClamp: { default: null, "@container conversation (max-width: 480px)": 2 },
    overflow: "hidden",
    overflowWrap: "anywhere",
    textOverflow: "ellipsis",
    whiteSpace: { default: "nowrap", "@container conversation (max-width: 480px)": "normal" },
    fontWeight: weight.medium,
    color: color.foreground,
  },
});

interface Props {
  session?: AgentSessionSummary;
  title: string;
}

export function SessionIdentity({ session, title }: Props): ReactElement {
  const header = (more?: ReactElement) => (
    <div {...stylex.props(si.header)}>
      <SessionHeading title={title} />
      {more}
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
    <Tooltip disabled={!clipped}>
      <h1 ref={heading} dir="auto" {...stylex.props(si.title, typeStep.uiMd)}>
        {title}
      </h1>
      <Tooltip.Content placement="bottom">{title}</Tooltip.Content>
    </Tooltip>
  );
}
