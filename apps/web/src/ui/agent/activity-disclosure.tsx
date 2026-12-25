import * as stylex from "@stylexjs/stylex";
import { reveal } from "@/ui/atoms/reveal";
import { type ComponentPropsWithoutRef, type ReactNode } from "react";
import { Children, useId, useLayoutEffect, useRef, useState } from "react";
import { clsx } from "clsx";
import {
  color,
  edge,
  leading,
  motion,
  radius,
  space,
  surface,
  type,
} from "@flame/ui/tokens.stylex";
import {
  vocab,
  ButtonPrimitive,
  Disclosure,
  ContentVisibility,
  ProgressBar,
  handoffFocus,
  Tooltip,
  type Tone,
} from "@flame/ui";

import { Icon, type IconName } from "@/ui/icons/index";
import { toneInk } from "@flame/ui/tone-ink";
import { chevron } from "@/ui/atoms/chevron";

type ActivityTone = Extract<Tone, "default" | "warning" | "danger">;

type ActivityShell = "line" | "card";

type ActivityLeading = { icon: IconName; leading?: never } | { icon?: never; leading: ReactNode };

export const SETTLED_APPROVAL_SLOT = "approval-settled";

const styles = stylex.create({
  frame: { minWidth: 0 },
  frameCard: {
    overflow: "clip",
    borderRadius: radius.card,
    backgroundColor: surface.card,
    borderWidth: edge.control,
    borderStyle: "solid",
    borderColor: surface.border,
  },
  header: { display: "flex", minWidth: 0, alignItems: "center" },
  trigger: {
    display: "flex",
    minWidth: 0,
    flex: 1,
    alignItems: "center",
    textAlign: "start",
  },
  triggerFit: { flex: "0 1 auto" },
  triggerLine: {
    gap: space.s2,
    paddingBlock: space.s0_5,
    paddingInlineEnd: space.s1,
    paddingInlineStart: 0,
  },
  triggerCard: {
    gap: space.s3,
    lineHeight: leading.body,
    paddingBlock: space.s1_5,
    paddingRight: space.s3,
    paddingLeft: space.s3,
    minHeight: space.s8,
    backgroundColor: { default: null, ":hover": surface.hover },
    transitionProperty: "color, background-color",
    transitionDuration: motion.color,
    transitionTimingFunction: motion.easeState,
  },
  mark: { display: "grid", flexShrink: 0, placeItems: "center", height: space.s4 },
  markLine: { width: space.s4 },
  markCard: { width: space.s5 },
  markFramed: { height: space.s5, borderRadius: radius.sm },
  trayNeutral: { backgroundColor: surface.default },
  trayWarning: { backgroundColor: surface.warningSoft },
  trayNegative: { backgroundColor: surface.dangerSoft },
  label: {
    display: "flex",
    minWidth: 0,
    flexShrink: 1,
    alignItems: "center",
    color: "var(--row-ink)",
  },
  // An inline detail gives way before the verb it qualifies.
  labelBeforeDetail: { flexShrink: 0, maxWidth: "60%" },
  detail: {
    display: "flex",
    minWidth: 0,
    flex: "0 1 auto",
    alignItems: "center",
    lineHeight: leading.snug,
    color: "var(--row-detail-ink)",
  },
  // A preview fills what the trigger leaves; sized by its content it would squeeze the label away.
  preview: { flex: "1 1 0" },
  previewLine: { paddingInlineStart: space.s2 },
  previewCard: { paddingInlineEnd: space.s3 },
  trailing: {
    display: { default: "flex", ":empty": "none" },
    flexShrink: 0,
    alignItems: "center",
    gap: space.s1_5,
    color: color.foregroundFaint,
    fontVariantNumeric: "tabular-nums",
  },
  headerPublishes: {
    "--row-ink": { default: color.muted, ":hover": color.foreground },
    "--row-detail-ink": { default: color.foregroundFaint, ":hover": color.muted },
  },
  headerCurrent: { "--row-ink": color.foreground, "--row-detail-ink": color.muted },
  headerPublishesDim: {
    "--row-ink": { default: color.foregroundFaint, ":hover": color.muted },
    "--row-detail-ink": color.foregroundFaint,
  },
  // The name of what has a page carries the line, as the name of a file does.
  name: { color: "var(--row-ink)" },
  note: { flex: "1 1 0", minWidth: 0, color: color.foregroundFaint },
  // In line with the icon of a borderless button in the rows around it.
  leads: {
    display: "flex",
    flexShrink: 0,
    marginInlineEnd: "calc(var(--spacing) * 1 + (var(--control-height-sm) - var(--icon-md)) / 2)",
    color: "var(--row-ink)",
  },
  chevron: {
    pointerEvents: "none",
    display: "flex",
    marginInlineStart: "calc(var(--spacing) * -1)",
    color: color.foregroundFaint,
  },
  actions: {
    display: "flex",
    flexShrink: 0,
    alignItems: "center",
    gap: space.s0_5,
    paddingLeft: space.s0_5,
    paddingRight: space.s2,
  },
  bodyLine: { paddingInlineStart: space.s6 },
  bodyCard: { paddingInline: space.s3 },
  bodyRows: { paddingBlock: space.s1_5 },
});

const LINE_HEIGHT = "max(var(--control-height-md), var(--control-target-min))";

export const activityLine = stylex.create({
  row: {
    minHeight: LINE_HEIGHT,
    lineHeight: leading.body,
  },
  // Text that opens a reply takes the exact place of the line that waited for it.
  openingText: {
    minHeight: LINE_HEIGHT,
    paddingBlock: `calc((${LINE_HEIGHT} - 1lh) / 2)`,
  },
  group: {
    marginInlineStart: `calc(-1 * ${space.s4})`,
    paddingInlineStart: `calc(${space.s4} - 1px)`,
    borderInlineStartWidth: "1px",
    borderInlineStartStyle: "solid",
    borderInlineStartColor: surface.separator,
  },
});

const TRAY_TONE = {
  default: styles.trayNeutral,
  warning: styles.trayWarning,
  danger: styles.trayNegative,
} as const satisfies Record<ActivityTone, unknown>;

const SHELL_SKINS = {
  line: {
    trigger: [styles.triggerLine, activityLine.row],
    mark: styles.markLine,
    text: type.uiMd,
    iconSize: "md",
    preview: styles.previewLine,
    body: styles.bodyLine,
  },
  card: {
    trigger: styles.triggerCard,
    mark: styles.markCard,
    text: type.uiMd,
    iconSize: "md",
    preview: styles.previewCard,
    body: styles.bodyCard,
  },
} as const;

type AgentActivityDisclosureProps = Omit<ComponentPropsWithoutRef<"div">, "children"> &
  ActivityLeading & {
    label: ReactNode;
    /** What the row says, shown on hover while the row cuts it short. */
    fullText?: string;
    detail?: ReactNode;
    preview?: ReactNode;
    trailing?: ReactNode;
    actions?: ReactNode;
    feedback?: ReactNode;
    open: boolean;
    onOpenChange: (open: boolean) => void;
    progress?: { value: number; label: string };
    tone?: ActivityTone;
    ink?: "dim";
    shell: ActivityShell;
    summaryId?: string;
    children?: ReactNode;
    contentInset?: "rows";
    contentClassName?: string;
    revealOnOpen?: boolean;
  };

export function AgentActivityDisclosure({
  icon,
  leading,
  label,
  fullText,
  detail,
  preview,
  trailing,
  actions,
  feedback,
  open,
  onOpenChange,
  progress,
  tone = "default",
  ink,
  shell,
  summaryId,
  children,
  className,
  contentInset,
  contentClassName,
  revealOnOpen,
  ...props
}: AgentActivityDisclosureProps) {
  const skin = SHELL_SKINS[shell];
  const ownSummaryId = useId();
  const triggerId = summaryId ?? ownSummaryId;
  const disclosable = children != null;
  const hasActions = Children.count(actions) > 0;
  return (
    <Disclosure.Root
      {...props}
      open={open}
      disabled={!disclosable}
      onOpenChange={(next) => onOpenChange(next)}
      data-slot="agent-activity-disclosure"
      data-tone={tone}
      data-shell={shell}
      className={clsx(
        stylex.props(styles.frame, shell === "card" && styles.frameCard).className,
        className,
      )}
    >
      <div
        data-slot="agent-activity-header"
        className={clsx(
          stylex.props(
            reveal.host,
            styles.header,
            ink === "dim" ? styles.headerPublishesDim : styles.headerPublishes,
          ).className,
        )}
      >
        <TriggerShell
          disclosable={disclosable}
          shell={shell}
          id={triggerId}
          fullText={fullText}
          className={
            stylex.props(styles.trigger, skin.trigger, preview != null && styles.triggerFit)
              .className
          }
        >
          <ActivityMark icon={icon} leading={leading} tone={tone} shell={shell} />
          <ActivityWords label={label} detail={detail} trailing={trailing} text={skin.text} />
          {disclosable && <ActivityChevron open={open} />}
        </TriggerShell>
        {preview != null && (
          <span
            aria-hidden
            data-slot="agent-activity-preview"
            {...stylex.props(
              styles.detail,
              styles.preview,
              vocab.truncate,
              skin.text,
              skin.preview,
            )}
          >
            {preview}
          </span>
        )}
        {hasActions && (
          <div data-focus-inset="" {...stylex.props(styles.actions)}>
            {actions}
          </div>
        )}
      </div>
      {progress && <ProgressBar value={progress.value} aria-label={progress.label} size="sm" />}
      {feedback}
      {disclosable && (
        <ActivityPanel
          open={open}
          labelledBy={triggerId}
          shell={shell}
          contentInset={contentInset}
          contentClassName={contentClassName}
          revealOnOpen={revealOnOpen}
        >
          {children}
        </ActivityPanel>
      )}
    </Disclosure.Root>
  );
}

type ActivityWordsProps = Pick<AgentActivityDisclosureProps, "label" | "detail" | "trailing"> & {
  text: (typeof SHELL_SKINS)[ActivityShell]["text"];
};

function ActivityWords({ label, detail, trailing, text }: ActivityWordsProps) {
  return (
    <>
      <span
        data-slot="agent-activity-label"
        {...stylex.props(
          styles.label,
          vocab.truncate,
          text,
          detail != null && styles.labelBeforeDetail,
        )}
      >
        {label}
      </span>
      {detail != null && (
        <span {...stylex.props(styles.detail, vocab.truncate, text)}>
          {/* Text in a flex box clips without an ellipsis. */}
          {typeof detail === "string" ? (
            <span {...stylex.props(vocab.truncate)}>{detail}</span>
          ) : (
            detail
          )}
        </span>
      )}
      {trailing != null && <span {...stylex.props(styles.trailing, text)}>{trailing}</span>}
    </>
  );
}

type AgentActivityLinkProps = Omit<ComponentPropsWithoutRef<"div">, "children"> &
  Pick<AgentActivityDisclosureProps, "label" | "trailing" | "fullText" | "actions"> & {
    icon: IconName;
    name: string;
    /** What goes on there, in the room the line has left. */
    note?: ReactNode;
    /** Its page is the one that shows. */
    current?: boolean;
    onOpen(origin: HTMLElement): void;
  };

// Controls that go once they are used leave the focus to their line.
function leaveFocusToLine(controls: HTMLElement | null) {
  if (!controls) return;
  const line = controls.parentElement?.querySelector<HTMLElement>(
    '[data-slot="agent-activity-trigger"]',
  );
  return () => void handoffFocus(controls, line);
}

/** A line like those that open in place, for a step with a page of its own beside the conversation. */
export function AgentActivityLink({
  icon,
  label,
  name,
  fullText,
  trailing,
  note,
  actions,
  current = false,
  onOpen,
  className,
  ...props
}: AgentActivityLinkProps) {
  const { text, trigger, iconSize } = SHELL_SKINS.line;
  const hasActions = Children.count(actions) > 0;
  return (
    <div
      {...props}
      data-slot="agent-activity-link"
      className={clsx(stylex.props(styles.frame).className, className)}
    >
      <div
        data-slot="agent-activity-header"
        {...stylex.props(
          reveal.host,
          styles.header,
          styles.headerPublishes,
          current && styles.headerCurrent,
        )}
      >
        <Tooltip disabled={fullText === undefined} canOpen={cutsText}>
          <ButtonPrimitive
            data-slot="agent-activity-trigger"
            data-chrome-focus=""
            aria-current={current ? "true" : undefined}
            onClick={({ currentTarget }) => onOpen(currentTarget)}
            className={stylex.props(styles.trigger, trigger).className}
          >
            <ActivityMark icon={icon} leading={undefined} tone="default" shell="line" />
            <ActivityWords
              label={label}
              detail={<bdi {...stylex.props(vocab.truncate, styles.name)}>{name}</bdi>}
              trailing={trailing}
              text={text}
            />
            <span {...stylex.props(styles.note, vocab.truncate, text)}>{note}</span>
            <span
              aria-hidden
              data-reveal={current ? undefined : "hover"}
              {...stylex.props(styles.leads, !current && reveal.shown)}
            >
              <Icon name="panel-r" size={iconSize} />
            </span>
          </ButtonPrimitive>
          <Tooltip.Content>
            <span aria-hidden="true" dir="auto">
              {fullText}
            </span>
          </Tooltip.Content>
        </Tooltip>
        {hasActions && (
          <div ref={leaveFocusToLine} data-focus-inset="" {...stylex.props(styles.actions)}>
            {actions}
          </div>
        )}
      </div>
    </div>
  );
}

function ActivityChevron({ open }: { open: boolean | undefined }) {
  return (
    <span
      aria-hidden
      data-slot="agent-activity-chevron"
      data-open={open ? "" : undefined}
      {...stylex.props(chevron.base, styles.chevron, !open && chevron.shut)}
    >
      <Icon name="chevron-down" size="xs" />
    </span>
  );
}

// A line shell never frames its mark; a card or row frames an icon in a tone tray.
function ActivityMark({
  icon,
  leading,
  tone,
  shell,
}: {
  icon: IconName | undefined;
  leading: ReactNode;
  tone: ActivityTone;
  shell: ActivityShell;
}) {
  const skin = SHELL_SKINS[shell];
  const framed = shell !== "line" && icon !== undefined;
  return (
    <span
      aria-hidden
      data-slot="agent-activity-mark"
      data-framed={framed ? "" : undefined}
      data-tone={tone}
      {...stylex.props(
        styles.mark,
        skin.mark,
        framed && [styles.markFramed, TRAY_TONE[tone]],
        toneInk[tone],
      )}
    >
      {leading ?? (icon ? <Icon name={icon} size={skin.iconSize} /> : null)}
    </span>
  );
}

// The panel stays mounted while closed so its content keeps its state; it is
// inert and hidden from assistive technology until opened.
function ActivityPanel({
  open,
  labelledBy,
  shell,
  contentInset,
  contentClassName,
  revealOnOpen,
  children,
}: {
  open: boolean;
  labelledBy: string;
  shell: ActivityShell;
  contentInset?: "rows";
  contentClassName?: string;
  revealOnOpen?: boolean;
  children: ReactNode;
}) {
  const panel = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const element = panel.current;
    if (!open || !revealOnOpen || !element) return;

    // A scroll request during the opening transition can be clamped to the old height.
    const observer = new ResizeObserver(() => {
      if (!element.clientHeight || element.scrollHeight > element.clientHeight + 1) return;
      observer.disconnect();
      element.scrollIntoView({ block: "nearest", inline: "nearest" });
    });
    observer.observe(element);
    return () => observer.disconnect();
  }, [open, revealOnOpen]);

  return (
    <Disclosure.Content
      ref={panel}
      keepMounted
      hidden={false}
      inert={!open}
      aria-hidden={!open || undefined}
      role="region"
      aria-labelledby={labelledBy}
    >
      <div {...stylex.props(SHELL_SKINS[shell].body)}>
        <div
          className={clsx(
            stylex.props(contentInset === "rows" && styles.bodyRows).className,
            contentClassName,
          )}
        >
          <AgentActivityBody open={open}>{children}</AgentActivityBody>
        </div>
      </div>
    </Disclosure.Content>
  );
}

const cutsText = (row: Element): boolean =>
  [...row.querySelectorAll("span")].some(
    (part) =>
      part.scrollWidth > part.clientWidth && getComputedStyle(part).textOverflow === "ellipsis",
  );

function TriggerShell({
  disclosable,
  shell,
  id,
  fullText,
  className,
  children,
}: {
  disclosable: boolean;
  shell: ActivityShell;
  id: string;
  fullText: string | undefined;
  className?: string;
  children: ReactNode;
}) {
  const trigger = disclosable ? (
    <Disclosure.Trigger
      render={<ButtonPrimitive />}
      id={id}
      type="button"
      data-slot="agent-activity-trigger"
      data-chrome-focus={shell === "line" ? "" : undefined}
      data-focus-inset={shell === "card" ? "" : undefined}
      className={className}
    >
      {children}
    </Disclosure.Trigger>
  ) : (
    <div
      id={id}
      data-slot="agent-activity-trigger"
      tabIndex={-1}
      data-chrome-focus=""
      className={className}
    >
      {children}
    </div>
  );
  return (
    <Tooltip disabled={fullText === undefined} canOpen={cutsText}>
      {trigger}
      <Tooltip.Content>
        <span aria-hidden="true" dir="auto">
          {fullText}
        </span>
      </Tooltip.Content>
    </Tooltip>
  );
}

export function AgentActivityBody({ open, children }: { open: boolean; children: ReactNode }) {
  const [revealed, setRevealed] = useState(open);
  if (open && !revealed) setRevealed(true);
  return revealed ? <ContentVisibility visible={open}>{children}</ContentVisibility> : null;
}
