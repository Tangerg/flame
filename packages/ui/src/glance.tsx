import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import {
  createContext,
  use,
  useId,
  useMemo,
  type ComponentPropsWithRef,
  type KeyboardEvent,
  type ReactNode,
  type RefObject,
} from "react";
import { ButtonPrimitive } from "./button-primitive";
import { handoffFocus } from "./focus";
import { Icon, type IconGlyph } from "./font-scale";
import { useHeadingTag } from "./heading-level";
import { Spinner } from "./spinner";
import {
  color,
  layout,
  radius,
  space,
  surface,
  type,
  weight,
} from "./tokens.stylex";
import type { Tone } from "./tone";
import { toneInk } from "./tone-ink";
import { vocab } from "./vocabulary";

const ENGAGED = ":has(:focus-visible, [data-pending])" as const;

const styles = stylex.create({
  list: {
    display: "flex",
    flexDirection: "column",
    flex: 1,
    gap: space.s2,
    minWidth: 0,
    minHeight: 0,
    padding: layout.menuInset,
    overflowY: "auto",
    overscrollBehavior: "contain",
    scrollPaddingBlock: layout.menuInset,
    outline: "none",
  },
  section: { display: "flex", flexDirection: "column", minWidth: 0 },
  heading: {
    margin: 0,
    paddingInline: space.s2,
    paddingBlock: `${space.s1_5} ${space.s1}`,
    color: color.muted,
    fontWeight: weight.medium,
  },
  row: {
    "--row-meta": { default: "1", ":hover": "0", [ENGAGED]: "0" },
    "--row-actions": { default: "0", ":hover": "1", [ENGAGED]: "1" },
    "--row-events": { default: "none", ":hover": "auto", [ENGAGED]: "auto" },
    position: "relative",
    display: "flex",
    alignItems: "center",
    gap: space.s2,
    minWidth: 0,
    minHeight:
      "max(var(--menu-row-height, 2rem), var(--control-target-min, 0px))",
    paddingInline: space.s2,
    borderRadius: radius.menu,
  },
  pressable: {
    backgroundColor: {
      default: "transparent",
      ":hover": { default: null, "@media (hover: hover)": surface.default },
    },
    transitionProperty: "background-color",
    transitionDuration: "150ms",
    transitionTimingFunction: "var(--ease-smooth)",
  },
  subject: {
    display: "flex",
    alignItems: "center",
    gap: space.s2,
    flex: 1,
    minWidth: 0,
    padding: 0,
    color: color.foreground,
    textAlign: "start",
  },
  // The whole row takes the press; what stands at its end stays above it.
  press: {
    borderWidth: 0,
    backgroundColor: "transparent",
    outline: "none",
    cursor: "var(--cursor-interactive)",
    "::after": {
      content: '""',
      position: "absolute",
      inset: 0,
      borderRadius: "inherit",
    },
    ":focus-visible::after": {
      outline: "var(--focus-ring)",
      outlineOffset: "var(--focus-inset-offset)",
    },
  },
  icon: { flexShrink: 0, color: color.muted },
  spinner: { color: color.muted },
  label: { flex: 1, minWidth: 0 },
  end: {
    display: "grid",
    flexShrink: 0,
    alignItems: "center",
    justifyItems: "end",
    maxWidth: "50%",
  },
  meta: {
    gridArea: "1 / 1",
    minWidth: 0,
    maxWidth: "100%",
    color: color.muted,
    fontVariantNumeric: "tabular-nums",
    pointerEvents: "none",
  },
  givesWay: {
    opacity: { default: "var(--row-meta)", "@media (hover: none)": 0 },
  },
  actions: {
    gridArea: "1 / 1",
    position: "relative",
    display: "flex",
    alignItems: "center",
    // A borderless icon button ends its glyph, not its fill, on the row's text edge.
    marginInlineEnd: `calc(-1 * ${space.s1})`,
    opacity: { default: "var(--row-actions)", "@media (hover: none)": 1 },
    pointerEvents: {
      default: "var(--row-events)",
      "@media (hover: none)": "auto",
    },
  },
});

interface GlancePlace {
  opener: RefObject<HTMLElement | null>;
  leave(): void;
}

const GlanceContext = createContext<GlancePlace | null>(null);

/** Whether this shows among the rows of a glance, where one row says it all. */
export function useInGlance(): boolean {
  return use(GlanceContext) !== null;
}

const PRESS = "data-glance-press";

function moveBetweenRows(event: KeyboardEvent<HTMLElement>) {
  if (event.defaultPrevented || event.altKey || event.metaKey || event.ctrlKey)
    return;
  const rows = [
    ...event.currentTarget.querySelectorAll<HTMLElement>(`[${PRESS}]`),
  ];
  const held = (event.target as Element)
    .closest('[data-slot="glance-row"]')
    ?.querySelector<HTMLElement>(`[${PRESS}]`);
  const at = held ? rows.indexOf(held) : -1;
  const next = {
    ArrowDown: rows[Math.min(at + 1, rows.length - 1)],
    ArrowUp: rows[Math.max(at - 1, 0)],
    Home: rows[0],
    End: rows.at(-1),
  }[event.key];
  if (!next) return;
  event.preventDefault();
  next.focus();
}

// A row can go while it is used, such as a command that was just stopped.
function keepFocusInGlance(row: HTMLDivElement | null) {
  if (!row) return;
  const glance = row.closest<HTMLElement>('[data-slot="glance"]');
  return () => void handoffFocus(row, glance);
}

export interface GlanceProps extends ComponentPropsWithRef<"div"> {
  /** What brought the glance up, where a page opened from a row returns to. */
  opener: RefObject<HTMLElement | null>;
  /** A row led somewhere else. */
  onLeave(): void;
}

/** What someone wants to know without leaving the page, in groups of short rows. */
export function Glance({
  opener,
  onLeave,
  className,
  onKeyDown,
  ...props
}: GlanceProps) {
  const place = useMemo(() => ({ opener, leave: onLeave }), [opener, onLeave]);
  const styled = stylex.props(styles.list);
  return (
    <GlanceContext value={place}>
      <div
        data-slot="glance"
        tabIndex={-1}
        {...props}
        onKeyDown={(event) => {
          onKeyDown?.(event);
          moveBetweenRows(event);
        }}
        {...styled}
        className={clsx(styled.className, className)}
      />
    </GlanceContext>
  );
}

export function GlanceSection({
  title,
  children,
}: {
  title?: ReactNode;
  children: ReactNode;
}) {
  const Tag = useHeadingTag();
  const id = useId();
  return (
    <section
      data-slot="glance-section"
      aria-labelledby={title ? id : undefined}
      {...stylex.props(styles.section)}
    >
      {title && (
        <Tag id={id} {...stylex.props(styles.heading, type.uiXs)}>
          {title}
        </Tag>
      )}
      {children}
    </section>
  );
}

export interface GlanceRowProps {
  icon: IconGlyph;
  label: ReactNode;
  /** The whole label, where the row may cut it short. */
  title?: string;
  /** What it comes to, at the end of the row. */
  meta?: ReactNode;
  tone?: Tone;
  /** Stand in for the meta while the row is hovered or focused. */
  actions?: ReactNode;
  disabled?: boolean;
  /** What the press started here is still under way. */
  isPending?: boolean;
  /** The press does something here instead of leading somewhere else. */
  stays?: boolean;
  /** `origin` still stands once the rows are gone. */
  onPress?(origin: HTMLElement): void;
}

export function GlanceRow({
  icon,
  label,
  title,
  meta,
  tone,
  actions,
  disabled,
  isPending,
  stays,
  onPress,
}: GlanceRowProps) {
  const place = use(GlanceContext);
  const metaId = useId();
  const subject = (
    <>
      {isPending ? (
        <Spinner size="sm" color="current" {...stylex.props(styles.spinner)} />
      ) : (
        <Icon
          glyph={icon}
          size="md"
          {...stylex.props(styles.icon, tone && toneInk[tone])}
        />
      )}
      <span {...stylex.props(styles.label, vocab.truncate, type.uiMd)}>
        {label}
      </span>
    </>
  );
  return (
    <div
      ref={keepFocusInGlance}
      data-slot="glance-row"
      {...stylex.props(styles.row, onPress && !disabled && styles.pressable)}
    >
      {onPress ? (
        <ButtonPrimitive
          {...{ [PRESS]: "" }}
          title={title}
          aria-describedby={meta ? metaId : undefined}
          disabled={disabled}
          isPending={isPending}
          onClick={({ currentTarget }) => {
            onPress(place?.opener.current ?? currentTarget);
            if (!stays) place?.leave();
          }}
          {...stylex.props(styles.subject, styles.press)}
        >
          {subject}
        </ButtonPrimitive>
      ) : (
        <span title={title} {...stylex.props(styles.subject)}>
          {subject}
        </span>
      )}
      {(meta || actions) && (
        <span {...stylex.props(styles.end)}>
          {meta && (
            <span
              id={metaId}
              {...stylex.props(
                styles.meta,
                vocab.truncate,
                type.uiSm,
                Boolean(actions) && styles.givesWay,
              )}
            >
              {meta}
            </span>
          )}
          {actions && <span {...stylex.props(styles.actions)}>{actions}</span>}
        </span>
      )}
    </div>
  );
}
