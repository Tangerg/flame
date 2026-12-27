import * as stylex from "@stylexjs/stylex";
import { type ReactElement, useRef } from "react";
import { type AgentSessionSummary } from "@/features/agent/public/session";
import {
  SessionActionsMenu,
  SessionDialogHost,
} from "@/features/navigation/public/SessionActionsMenu";
import { Button, Tooltip, useClampedText, vocab } from "@flame/ui";
import { color, space, type as typeStep, weight } from "@flame/ui/tokens.stylex";
import { ArrivingText } from "@/ui/agent/index";
import { Icon } from "@/ui/icons/index";

const compactIdentity = "@container session-identity (max-width: 18rem)";

const si = stylex.create({
  header: {
    display: "flex",
    flex: "1 1 16rem",
    containerName: "session-identity",
    containerType: "inline-size",
    minHeight: "var(--window-header-height)",
    minWidth: 0,
    alignItems: "center",
  },
  heading: {
    margin: 0,
    minWidth: 0,
    maxWidth: "36rem",
    display: "flex",
  },
  trigger: {
    "--ghost-hang": 1,
    gap: space.s1_5,
    minWidth: 0,
    textAlign: "start",
  },
  title: {
    minWidth: 0,
    display: { default: "block", [compactIdentity]: "-webkit-box" },
    WebkitBoxOrient: "vertical",
    WebkitLineClamp: { default: null, [compactIdentity]: 2 },
    overflow: "hidden",
    overflowWrap: "anywhere",
    textOverflow: "ellipsis",
    whiteSpace: { default: "nowrap", [compactIdentity]: "normal" },
    fontWeight: weight.medium,
    color: color.foreground,
  },
});

interface Props {
  session?: AgentSessionSummary;
  title: string;
}

export function SessionIdentity({ session, title }: Props): ReactElement {
  const text = useRef<HTMLSpanElement>(null);
  const clipped = useClampedText(text, title, session?.id);
  const label = (
    <span ref={text} dir="auto" {...stylex.props(si.title, typeStep.uiMd)}>
      <ArrivingText>{title}</ArrivingText>
    </span>
  );
  const header = (more?: ReactElement) => (
    <div {...stylex.props(si.header)}>
      <Tooltip disabled={!clipped}>
        <h1 aria-label={title} {...stylex.props(si.heading)}>
          {more ?? label}
        </h1>
        <Tooltip.Content placement="bottom">{title}</Tooltip.Content>
      </Tooltip>
    </div>
  );

  if (!session) return header();
  // A different Session retires both open menus and unfinished dialogs.
  return (
    <SessionDialogHost key={session.id}>
      <SessionActionsMenu
        session={{
          ...session,
          workspaceId: session.workspace.id,
          workspacePath: session.workspace.path,
        }}
        renderTarget={header}
        renderTrigger={(ref, name) => (
          <Button
            ref={ref}
            aria-label={name}
            variant="ghost"
            size="sm"
            {...stylex.props(si.trigger)}
          >
            {label}
            <Icon name="chevron-down" size="sm" {...stylex.props(vocab.muted)} />
          </Button>
        )}
      />
    </SessionDialogHost>
  );
}
