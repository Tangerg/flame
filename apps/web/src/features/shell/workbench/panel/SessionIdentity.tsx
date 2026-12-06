import { useNotifications } from "@/features/notifications/public/notifier";
import * as stylex from "@stylexjs/stylex";
import { type ReactElement, type ReactNode, useId, useRef } from "react";
import { basename } from "@/lib/path";
import { ContextMenu, DropdownMenu, Icon } from "@/ui/index";
import { iconGlyph } from "@/ui/icons/index";
import { useT } from "@/lib/i18n/index";
import { writeToClipboard } from "@/lib/clipboard";
import { IconButton, Tooltip, useClampedText, vocab } from "@flame/ui";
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
  copySummary: {
    display: "grid",
    minWidth: 0,
    gap: space.s0_5,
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
  sessionId: string;
  title: string;
  workspacePath?: string;
  detail?: ReactNode;
}

interface CopyChoice {
  id: string;
  label: string;
  path?: string;
  copy: () => void;
}

export function SessionIdentity({ sessionId, title, workspacePath, detail }: Props): ReactElement {
  const { messages } = useNotifications();
  const t = useT();
  const workspaceName = workspacePath ? basename(workspacePath) : undefined;
  const copies: CopyChoice[] = [
    ...(workspacePath
      ? [
          {
            id: "cwd",
            label: t("session.identity.copyCwd"),
            path: workspacePath,
            copy: () =>
              void writeToClipboard(messages.show, workspacePath, {
                successLabel: t("session.identity.copiedCwd"),
              }),
          },
        ]
      : []),
    ...(sessionId !== ""
      ? [
          {
            id: "id",
            label: t("session.identity.copyId"),
            copy: () =>
              void writeToClipboard(messages.show, sessionId, {
                successLabel: t("session.identity.copiedId"),
              }),
          },
        ]
      : []),
  ];

  const header = (
    <div {...stylex.props(si.header)}>
      <div {...stylex.props(si.identity)}>
        <SessionHeading title={title} />
        {copies.length > 0 && (
          <DropdownMenu.Root>
            <DropdownMenu.Trigger
              render={
                <IconButton
                  icon={iconGlyph("more")}
                  size="sm"
                  aria-label={t("session.row.more", { title })}
                />
              }
            />
            <DropdownMenu.Content align="start" sideOffset={4} aria-label={title}>
              <CopyMenuItems Item={DropdownMenu.Item} copies={copies} />
            </DropdownMenu.Content>
          </DropdownMenu.Root>
        )}
      </div>
      <div {...stylex.props(si.context)}>
        {detail}
        {workspacePath && (
          <Tooltip
            label={
              workspacePath !== workspaceName ? (
                <span dir="ltr" {...stylex.props(si.path)}>
                  {workspacePath}
                </span>
              ) : undefined
            }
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

  if (copies.length === 0) return header;
  // Session ID keys both menus so an open menu retires with its Session instead of
  // retargeting its copy actions to the next one.
  return (
    <ContextMenu.Root key={sessionId}>
      <ContextMenu.Trigger render={header} />
      <ContextMenu.Content aria-label={title}>
        <CopyMenuItems Item={ContextMenu.Item} copies={copies} />
      </ContextMenu.Content>
    </ContextMenu.Root>
  );
}

function CopyMenuItems({
  Item,
  copies,
}: {
  Item: typeof ContextMenu.Item | typeof DropdownMenu.Item;
  copies: readonly CopyChoice[];
}) {
  const detailPrefix = useId();
  return copies.map(({ id, label, path, copy }) => {
    const labelNode = <span {...stylex.props(vocab.truncate)}>{label}</span>;
    const detailId = path ? `${detailPrefix}-${id}` : undefined;
    return (
      <Item
        key={id}
        layout="pickPlain"
        label={label}
        aria-label={label}
        aria-describedby={detailId}
        onClick={copy}
      >
        {path ? (
          <span {...stylex.props(si.copySummary)}>
            {labelNode}
            <span
              id={detailId}
              dir="ltr"
              {...stylex.props(si.path, face.mono, typeStep.uiXs, vocab.muted)}
            >
              {path}
            </span>
          </span>
        ) : (
          labelNode
        )}
      </Item>
    );
  });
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
