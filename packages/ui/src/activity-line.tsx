import * as stylex from "@stylexjs/stylex";
import { ChevronDown, PanelRight } from "@flame/icons/react";
import { clsx } from "clsx";
import {
  useId,
  useLayoutEffect,
  useState,
  type ComponentPropsWithoutRef,
  type ReactNode,
  type Ref,
} from "react";
import { actionVisibility } from "./action-visibility";
import { ActivityText, type ActivityValue } from "./activity-text";
import { ButtonPrimitive } from "./button-primitive";
import { ContentVisibility } from "./content-visibility";
import { Disclosure } from "./disclosure";
import { useClippedPath } from "./file-path";
import { handoffFocus } from "./focus";
import { Icon, type IconGlyph } from "./font-scale";
import { Spinner } from "./spinner";
import { color, leading, motion, space, type } from "./tokens.stylex";
import { Tooltip } from "./tooltip";
import { toneInk } from "./tone-ink";
import { vocab } from "./vocabulary";

const HEIGHT = "max(var(--control-height-md), var(--control-target-min))";
const NARROW = "@container activity (width < 22rem)";

export const activityLine = stylex.create({
  row: { minHeight: HEIGHT, lineHeight: leading.body },
  openingText: {
    minHeight: HEIGHT,
    paddingBlock: `calc((${HEIGHT} - 1lh) / 2)`,
  },
});

const styles = stylex.create({
  header: {
    display: "flex",
    minWidth: 0,
    alignItems: "center",
    containerType: "inline-size",
    containerName: "activity",
    "--activity-ink": { default: color.muted, ":hover": color.foreground },
    "--activity-detail": {
      default: color.foregroundFaint,
      ":hover": color.muted,
    },
  },
  current: {
    "--activity-ink": color.foreground,
    "--activity-detail": color.muted,
  },
  trigger: {
    display: "flex",
    minWidth: 0,
    flex: 1,
    alignItems: "center",
    paddingBlock: space.s0_5,
    paddingInlineEnd: space.s1,
    paddingInlineStart: 0,
    textAlign: "start",
    gap: space.s2,
    color: "var(--activity-ink)",
    borderWidth: 0,
    backgroundColor: "transparent",
  },
  mark: {
    position: "relative",
    display: "grid",
    placeItems: "center",
    flexShrink: 0,
    height: "var(--icon-md, 16px)",
    width: "var(--icon-md, 16px)",
    "::before": {
      content: '""',
      position: "absolute",
      insetBlock: 0,
      insetInlineStart: `calc(-1 * ${space.s1_5})`,
      borderInlineStartWidth: "2px",
      borderInlineStartStyle: "solid",
      borderRadius: 999,
      borderInlineStartColor: {
        default: "var(--focus)",
        "@media (forced-colors: active)": "Highlight",
      },
      opacity: {
        default: "var(--activity-focus, 0)",
        ":is([data-slot='activity-trigger']:focus-visible > *)": 1,
      },
    },
  },
  words: {
    display: "flex",
    minWidth: 0,
    alignItems: "center",
    flexWrap: { default: "nowrap", [NARROW]: "wrap" },
    gap: space.s2,
    rowGap: 0,
  },
  subject: {
    display: "flex",
    minWidth: 0,
    alignItems: "center",
    gap: space.s2,
  },
  phrase: { display: "flex", minWidth: 0, maxWidth: "100%" },
  verb: { flexShrink: 0, maxWidth: "60%" },
  detail: { color: "var(--activity-detail)", lineHeight: leading.snug },
  full: { width: "100%" },
  status: {
    display: { default: "flex", ":empty": "none" },
    flexShrink: 0,
    alignItems: "center",
    flexWrap: "wrap",
    maxWidth: "100%",
    overflowWrap: "anywhere",
    gap: space.s1_5,
    rowGap: 0,
    color: color.foregroundFaint,
    fontVariantNumeric: "tabular-nums",
  },
  note: {
    minWidth: 0,
    flex: "1 1 0",
    color: color.foregroundFaint,
    display: { default: "block", [NARROW]: "none" },
  },
  side: {
    display: "flex",
    flexShrink: 0,
    marginInlineEnd:
      "calc(var(--spacing) + (var(--control-height-sm) - var(--icon-md)) / 2)",
  },
  chevron: {
    flexShrink: 0,
    marginInlineStart: `calc(-1 * ${space.s1})`,
    color: color.foregroundFaint,
    transitionProperty: "rotate",
    transitionDuration: motion.fast,
    transitionTimingFunction: motion.easeState,
  },
  closed: { rotate: "-90deg" },
  actions: {
    display: { default: "flex", ":empty": "none" },
    alignItems: "center",
    flexShrink: 0,
    gap: space.s0_5,
    paddingInlineStart: space.s0_5,
    paddingInlineEnd: space.s2,
  },
  body: {
    minWidth: 0,
    paddingInlineStart: `calc(var(--icon-md, 16px) + ${space.s2})`,
    paddingBlock: space.s1_5,
  },
  path: {
    userSelect: "text",
    display: "block",
    marginBlockEnd: space.s1_5,
    color: color.foregroundFaint,
  },
});

type Text = string | ActivityValue;
type Tone = "default" | "warning" | "danger";
type FrameProps = Omit<ComponentPropsWithoutRef<"div">, "children">;

interface Heading {
  icon?: IconGlyph;
  label: Text;
  detail?: Text;
  status?: ReactNode;
  tone?: Tone;
  actions?: ReactNode;
  summaryId?: string;
}

export type ActivityLineProps = FrameProps &
  Heading & {
    notice?: ReactNode;
    children?: ReactNode;
  } & (
    | { open: boolean; onOpenChange(open: boolean): void }
    | { open?: never; onOpenChange?: never }
  );

export interface ActivityGroupProps {
  icon: IconGlyph;
  label: string;
  status?: ReactNode;
  closedProps?: FrameProps;
  autoOpen?: boolean;
  reveal?: boolean;
  children: ReactNode;
}

export interface ActivityLinkProps extends FrameProps {
  icon: IconGlyph;
  label: string;
  name: string;
  note?: string;
  status?: ReactNode;
  current?: boolean;
  actions?: ReactNode;
  onOpen(origin: HTMLElement): void;
}

const text = (part: Text) => (typeof part === "string" ? part : part.value);
const pathOf = (part?: Text) =>
  typeof part === "object" && part.kind === "path" ? part.value : undefined;
const clipped = (row: Element) =>
  Array.from(row.querySelectorAll("span,bdi")).some(
    (el) =>
      el.scrollWidth > el.clientWidth &&
      getComputedStyle(el).textOverflow === "ellipsis",
  );

function leaveToLine(controls: HTMLElement | null) {
  if (!controls) return;
  const line = controls.parentElement?.querySelector<HTMLElement>(
    '[data-slot="activity-trigger"]',
  );
  return () => void handoffFocus(controls, line);
}

type Destination = Pick<ActivityLinkProps, "current" | "note" | "onOpen">;

function ActivityHeader({
  icon,
  label,
  detail,
  status,
  actions,
  tone = "default",
  summaryId,
  expanded,
  link,
  pathRef,
}: Heading & {
  expanded?: boolean;
  link?: Destination;
  pathRef?: Ref<HTMLSpanElement>;
}) {
  const full = [text(label), detail && text(detail), link?.note]
    .filter(Boolean)
    .join(" ");
  const words = (
    <>
      <span
        aria-hidden
        data-slot="activity-mark"
        {...stylex.props(styles.mark, toneInk[tone])}
      >
        {icon ? <Icon glyph={icon} /> : <Spinner size="sm" color="current" />}
      </span>
      <span {...stylex.props(styles.words)}>
        <span {...stylex.props(styles.subject)}>
          <span
            data-slot="activity-label"
            {...stylex.props(styles.phrase, !!detail && styles.verb)}
          >
            <ActivityText
              value={label}
              styles={styles.full}
              wrap={expanded && !pathOf(detail)}
            />
          </span>
          {detail && (
            <span
              {...stylex.props(
                styles.phrase,
                !link && !pathOf(detail) && styles.detail,
              )}
            >
              <ActivityText value={detail} ref={pathRef} styles={styles.full} />
            </span>
          )}
        </span>
        {status != null && (
          <span
            {...stylex.props(
              styles.status,
              tone !== "default" && toneInk[tone],
            )}
          >
            {status}
          </span>
        )}
      </span>
      {link ? (
        <>
          <span {...stylex.props(styles.note, vocab.truncate)}>
            {link.note}
          </span>
          <span
            aria-hidden
            data-reveal={link.current ? undefined : "hover"}
            {...stylex.props(
              styles.side,
              !link.current && actionVisibility.shown,
            )}
          >
            <Icon glyph={PanelRight} />
          </span>
        </>
      ) : (
        expanded !== undefined && (
          <Icon
            glyph={ChevronDown}
            size="xs"
            {...stylex.props(styles.chevron, !expanded && styles.closed)}
          />
        )
      )}
    </>
  );
  const props = {
    id: summaryId,
    "data-slot": "activity-trigger",
    "data-chrome-focus": "",
    ...stylex.props(styles.trigger, type.uiMd, activityLine.row),
  };
  return (
    <div
      data-slot="activity-header"
      {...stylex.props(
        styles.header,
        actionVisibility.host,
        link?.current && styles.current,
      )}
    >
      <Tooltip canOpen={clipped}>
        {link ? (
          <ButtonPrimitive
            {...props}
            aria-current={link.current || undefined}
            onClick={({ currentTarget }) => link.onOpen(currentTarget)}
          >
            {words}
          </ButtonPrimitive>
        ) : expanded !== undefined ? (
          <Disclosure.Trigger render={<ButtonPrimitive />} {...props}>
            {words}
          </Disclosure.Trigger>
        ) : (
          <div {...props} data-copyable="" tabIndex={-1}>
            {words}
          </div>
        )}
        <Tooltip.Content placement="top start">
          <span aria-hidden dir="auto">
            {full}
          </span>
        </Tooltip.Content>
      </Tooltip>
      {actions && (
        <div
          ref={leaveToLine}
          data-focus-inset=""
          {...stylex.props(styles.actions)}
        >
          {actions}
        </div>
      )}
    </div>
  );
}

function ActivityBody({
  open,
  children,
}: {
  open: boolean;
  children: ReactNode;
}) {
  const [revealed, setRevealed] = useState(open);
  if (open && !revealed) setRevealed(true);
  return revealed ? (
    <ContentVisibility visible={open}>{children}</ContentVisibility>
  ) : null;
}

export function ActivityLine({
  icon,
  label,
  detail,
  tone = "default",
  status,
  actions,
  summaryId,
  notice,
  open: controlled,
  onOpenChange,
  children,
  className,
  ...props
}: ActivityLineProps) {
  const ownId = useId();
  const id = summaryId ?? ownId;
  const [local, setLocal] = useState(false);
  const expandable = children != null && typeof children !== "boolean";
  const open = expandable && (controlled ?? local);
  const { pathRef, expandedPath } = useClippedPath(
    open ? pathOf(detail) : undefined,
  );
  return (
    <Disclosure.Root
      {...props}
      open={open}
      onOpenChange={onOpenChange ?? setLocal}
      disabled={!expandable}
      data-slot="activity"
      data-tone={tone}
      className={clsx(stylex.props(vocab.min).className, className)}
    >
      <ActivityHeader
        icon={icon}
        label={label}
        detail={detail}
        tone={tone}
        status={status}
        actions={actions}
        summaryId={id}
        expanded={expandable ? open : undefined}
        pathRef={pathRef}
      />
      {notice}
      {expandable && (
        <Disclosure.Content
          keepMounted
          inert={!open}
          aria-hidden={!open || undefined}
          role="region"
          aria-labelledby={id}
        >
          <div {...stylex.props(styles.body)}>
            <ActivityBody open={open}>
              {expandedPath && (
                <ActivityText
                  value={{ kind: "path", value: expandedPath }}
                  styles={styles.path}
                  wrap
                />
              )}
              {children}
            </ActivityBody>
          </div>
        </Disclosure.Content>
      )}
    </Disclosure.Root>
  );
}

export function ActivityGroup({
  icon,
  label,
  status,
  closedProps,
  autoOpen = false,
  reveal = false,
  children,
}: ActivityGroupProps) {
  const [pinned, setPinned] = useState<boolean>();
  useLayoutEffect(() => {
    if (reveal) setPinned(true);
  }, [reveal]);
  const open = reveal || (pinned ?? autoOpen);
  return (
    <ActivityLine
      {...(!open && closedProps)}
      icon={icon}
      label={label}
      status={open ? undefined : status}
      open={open}
      onOpenChange={setPinned}
    >
      <div onFocusCapture={() => setPinned(true)}>{children}</div>
    </ActivityLine>
  );
}

export function ActivityLink({
  icon,
  label,
  name,
  note,
  current,
  actions,
  status,
  onOpen,
  ...props
}: ActivityLinkProps) {
  return (
    <div
      {...props}
      data-slot="activity-link"
      className={clsx(stylex.props(vocab.min).className, props.className)}
    >
      <ActivityHeader
        icon={icon}
        label={label}
        detail={name}
        status={status}
        actions={actions}
        link={{ note, current, onOpen }}
      />
    </div>
  );
}
