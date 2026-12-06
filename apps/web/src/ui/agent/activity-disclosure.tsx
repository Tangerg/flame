import * as stylex from "@stylexjs/stylex";
import { reveal } from "@/ui/atoms/reveal";
import { type ComponentProps, type ComponentPropsWithoutRef, type ReactNode } from "react";
import { Children, useId, useRef, useState } from "react";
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
import { vocab, ButtonPrimitive, ContentVisibility, Tooltip, useClampedText } from "@flame/ui";
import { Collapsible } from "@base-ui/react/collapsible";

import { ProgressBar } from "@flame/ui";
import { Icon, type IconName } from "@/ui/icons/index";
import { toneInk } from "@flame/ui/tone-ink";
import { chevron } from "@/ui/atoms/chevron";

type ActivityTone = "neutral" | "warning" | "negative";

type ActivityShell = "line" | "card";

type ActivityLeading = { icon: IconName; leading?: never } | { icon?: never; leading: ReactNode };

export const SETTLED_APPROVAL_SLOT = "approval-settled";

const styles = stylex.create({
  panel: {
    overflow: "clip",
    height: {
      default: "var(--collapsible-panel-height)",
      ":is([data-closed], [data-starting-style], [data-ending-style])": 0,
    },
    opacity: { default: 1, ":is([data-closed], [data-starting-style], [data-ending-style])": 0 },
    transitionProperty: "height, opacity",
    transitionDuration: motion.med,
    transitionTimingFunction: motion.easeOut,
  },
  frame: { minWidth: 0 },
  frameCard: {
    overflow: "clip",
    borderRadius: radius.card,
    backgroundColor: surface.card,
    borderWidth: edge.control,
    borderStyle: "solid",
    borderColor: surface.field,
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
  trayNeutral: { backgroundColor: surface.surface2 },
  trayWarning: { backgroundColor: surface.warningBadge },
  trayNegative: { backgroundColor: surface.negativeBadge },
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
  spacer: { minWidth: 0, flex: 1 },
  trailing: {
    display: "flex",
    minWidth: 0,
    flexShrink: 1,
    alignItems: "center",
    gap: space.s1_5,
    color: color.fgFaint,
    fontVariantNumeric: "tabular-nums",
  },
  headerPublishes: {
    "--row-ink": { default: color.fgMuted, ":hover": color.fg },
    "--row-detail-ink": { default: color.fgFaint, ":hover": color.fgMuted },
  },
  headerPublishesDim: {
    "--row-ink": { default: color.fgFaint, ":hover": color.fgMuted },
    "--row-detail-ink": color.fgFaint,
  },
  chevron: {
    pointerEvents: "none",
    display: "flex",
    marginInlineStart: "calc(var(--spacing) * -1)",
    color: color.fgFaint,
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

export const activityLine = stylex.create({
  row: {
    minHeight: "max(var(--control-height-sm), var(--control-target-min))",
    lineHeight: leading.body,
  },
});

export const stackedActivityDetail = stylex.create({
  header: { alignItems: "flex-start" },
  trigger: { flexWrap: "wrap", rowGap: space.s0_5 },
  detail: { flex: "0 0 100%", order: 1, paddingInlineStart: space.s6 },
  fullWidthHeader: { display: "grid", gridTemplateColumns: "minmax(0, 1fr) auto" },
  fullWidthTrigger: {
    // The action column reserves space beside the summary only.
    display: "grid",
    gridColumn: "1 / -1",
    gridRow: "1",
    gridTemplateColumns: "subgrid",
    columnGap: "normal",
  },
  contents: { display: "contents" },
  summary: {
    display: "flex",
    gridColumn: "1",
    gridRow: "1",
    alignItems: "center",
    minWidth: 0,
    gap: space.s2,
    paddingInlineEnd: space.s1,
  },
  fullWidthDetail: { gridColumn: "1 / -1", gridRow: "2", order: 0 },
  actions: { gridColumn: "2", gridRow: "1", zIndex: 1 },
});

const TRAY_TONE = {
  neutral: styles.trayNeutral,
  warning: styles.trayWarning,
  negative: styles.trayNegative,
} as const;

const SHELL_SKINS = {
  line: {
    trigger: [styles.triggerLine, activityLine.row],
    mark: styles.markLine,
    text: type.uiSm,
    iconSize: "sm",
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
    revealClippedLabel?: true;
    detail?: ReactNode;
    detailPlacement?: "inline" | "below";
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
  };

export function AgentActivityDisclosure({
  icon,
  leading,
  label,
  revealClippedLabel,
  detail,
  detailPlacement = "inline",
  preview,
  trailing,
  actions,
  feedback,
  open,
  onOpenChange,
  progress,
  tone = "neutral",
  ink,
  shell,
  summaryId,
  children,
  className,
  contentInset,
  contentClassName,
  ...props
}: AgentActivityDisclosureProps) {
  const skin = SHELL_SKINS[shell];
  const ownSummaryId = useId();
  const triggerId = summaryId ?? ownSummaryId;
  const disclosable = children != null;
  const stackDetail = detail != null && detailPlacement === "below";
  const hasActions = Children.count(actions) > 0;
  const fullWidthDetail = stackDetail && shell === "line" && hasActions && preview == null;
  const tooltipLabel =
    disclosable && revealClippedLabel && typeof label === "string" ? label : undefined;
  const labelRef = useRef<HTMLSpanElement>(null);
  const labelClipped = useClampedText(labelRef, tooltipLabel ?? "");
  const detailElement = detail != null && (
    <span
      {...stylex.props(
        styles.detail,
        stackDetail ? stackedActivityDetail.detail : vocab.truncate,
        fullWidthDetail && stackedActivityDetail.fullWidthDetail,
        skin.text,
      )}
    >
      {detail}
    </span>
  );
  return (
    <Collapsible.Root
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
        data-focus-unit=""
        className={clsx(
          stylex.props(
            reveal.host,
            styles.header,
            stackDetail && stackedActivityDetail.header,
            fullWidthDetail && stackedActivityDetail.fullWidthHeader,
            ink === "dim" ? styles.headerPublishesDim : styles.headerPublishes,
          ).className,
        )}
      >
        <TriggerShell
          disclosable={disclosable}
          shell={shell}
          id={triggerId}
          tooltip={tooltipLabel ? { label: tooltipLabel, disabled: !labelClipped } : undefined}
          className={
            stylex.props(
              styles.trigger,
              skin.trigger,
              preview != null && styles.triggerFit,
              stackDetail && stackedActivityDetail.trigger,
              fullWidthDetail && stackedActivityDetail.fullWidthTrigger,
            ).className
          }
        >
          <span
            {...stylex.props(
              fullWidthDetail ? stackedActivityDetail.summary : stackedActivityDetail.contents,
            )}
          >
            <ActivityMark icon={icon} leading={leading} tone={tone} shell={shell} />
            <span
              ref={tooltipLabel ? labelRef : undefined}
              data-slot="agent-activity-label"
              {...stylex.props(
                styles.label,
                stackDetail ? vocab.wrapText : vocab.truncate,
                skin.text,
                detail != null && !stackDetail && styles.labelBeforeDetail,
              )}
            >
              {label}
            </span>
            {!fullWidthDetail && detailElement}
            {disclosable && <ActivityChevron open={open} />}
            {preview == null && <span aria-hidden {...stylex.props(styles.spacer)} />}
            {trailing != null && (
              <span {...stylex.props(styles.trailing, type.uiXs)}>{trailing}</span>
            )}
          </span>
          {fullWidthDetail && detailElement}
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
          <div
            data-focus-inset=""
            {...stylex.props(styles.actions, fullWidthDetail && stackedActivityDetail.actions)}
          >
            {actions}
          </div>
        )}
      </div>
      {progress && <ProgressBar value={progress.value} label={progress.label} weight="seam" />}
      {feedback}
      {disclosable && (
        <ActivityPanel
          open={open}
          labelledBy={triggerId}
          shell={shell}
          contentInset={contentInset}
          contentClassName={contentClassName}
        >
          {children}
        </ActivityPanel>
      )}
    </Collapsible.Root>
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
  children,
}: {
  open: boolean;
  labelledBy: string;
  shell: ActivityShell;
  contentInset?: "rows";
  contentClassName?: string;
  children: ReactNode;
}) {
  return (
    <Collapsible.Panel
      keepMounted
      hidden={false}
      inert={!open}
      aria-hidden={!open || undefined}
      role="region"
      aria-labelledby={labelledBy}
      {...stylex.props(styles.panel)}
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
    </Collapsible.Panel>
  );
}

function TriggerShell({
  disclosable,
  shell,
  id,
  tooltip,
  className,
  children,
}: {
  disclosable: boolean;
  shell: ActivityShell;
  id: string;
  tooltip?: Pick<ComponentProps<typeof Tooltip>, "label" | "disabled">;
  className?: string;
  children: ReactNode;
}) {
  if (!disclosable) {
    return (
      <div id={id} className={className}>
        {children}
      </div>
    );
  }
  const trigger = (
    <Collapsible.Trigger
      render={<ButtonPrimitive />}
      id={id}
      type="button"
      data-slot="agent-activity-trigger"
      data-chrome-focus={shell === "line" ? "" : undefined}
      data-focus-inset={shell === "card" ? "" : undefined}
      className={className}
    >
      {children}
    </Collapsible.Trigger>
  );
  return tooltip ? <Tooltip {...tooltip}>{trigger}</Tooltip> : trigger;
}

export function AgentActivityBody({ open, children }: { open: boolean; children: ReactNode }) {
  const [revealed, setRevealed] = useState(open);
  if (open && !revealed) setRevealed(true);
  return revealed ? <ContentVisibility visible={open}>{children}</ContentVisibility> : null;
}
