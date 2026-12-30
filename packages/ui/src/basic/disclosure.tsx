import { ChevronDown } from "@flame/icons/react";
import { Collapsible as BaseCollapsible } from "@base-ui/react/collapsible";
import * as stylex from "@stylexjs/stylex";
import {
  createContext,
  use,
  useState,
  type ComponentPropsWithRef,
  type ReactNode,
  type Ref,
} from "react";
import { clsx } from "clsx";
import { composeClassName } from "../class-name";
import { controlStyles } from "../control.styles";
import { HeadingLevel, useHeadingLevel } from "../heading-level";
import { Icon } from "./font-scale";
import { DetailContext, SurfaceContext } from "../surface-context";
import {
  color,
  fontSize,
  layout,
  motion,
  space,
  weight,
} from "../tokens.stylex";

const RECORD = ":is([data-slot='record-list'] > *)";
const LAST_OF_RECORD =
  ":is([data-slot='record-list'] > [data-slot='disclosure'] > * > *)";

const styles = stylex.create({
  root: {
    "@layer components": {
      position: "relative",
      // The rows of a list bleed their fills into the gutter. This one has no fill, so it
      // takes the inset back to keep its text on the edge of the column.
      paddingInline: { default: null, [RECORD]: "var(--layout-row-inset)" },
    },
  },
  bar: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    gap: layout.controlGap,
  },
  lead: { flex: "1 1 12rem" },
  actions: {
    "--ghost-hang-end": 1,
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    justifyContent: "flex-end",
    gap: layout.controlGap,
    marginInlineStart: "auto",
    minWidth: 0,
  },
  // What is said between the heading and the content stands clear of both.
  notice: { marginBlock: { default: space.s2, ":empty": 0 } },
  heading: {
    "@layer components": {
      display: "flex",
      flexWrap: "wrap",
      alignItems: "center",
      gap: layout.controlGap,
      minWidth: 0,
      margin: 0,
      fontSize: "inherit",
      fontWeight: weight.medium,
      lineHeight: "inherit",
    },
  },
  detail: {
    "@layer components": {
      color: color.muted,
      fontSize: fontSize.uiSm,
      fontWeight: weight.regular,
    },
  },
  trigger: {
    "@layer components": {
      "--indicator": {
        default: color.muted,
        ":hover": { default: null, "@media (hover: hover)": color.foreground },
      },
      display: "flex",
      flex: 1,
      alignItems: "center",
      gap: space.s2,
      minWidth: 0,
      paddingBlock: space.s1,
      textAlign: "start",
      overflowWrap: "anywhere",
      cursor: "var(--cursor-interactive)",
    },
  },
  indicator: {
    "@layer components": {
      marginInlineStart: "auto",
      color: "var(--indicator, inherit)",
      transitionProperty: "rotate, color",
      transitionDuration: `${motion.fast}, ${motion.color}`,
      transitionTimingFunction: motion.easeState,
    },
  },
  turned: { "@layer components": { rotate: "-180deg" } },
  content: {
    "@layer components": {
      height: "var(--collapsible-panel-height)",
      // Only the animated axis clips, so rows inside can still bleed their fills sideways.
      overflowX: "visible",
      overflowY: "clip",
      transitionProperty: "height, opacity",
      transitionDuration: `${motion.med}, ${motion.fast}`,
      transitionTimingFunction: `${motion.easeState}, ${motion.easeOut}`,
    },
  },
  collapsed: { "@layer components": { height: 0, opacity: 0 } },
  // The heading above has no inline padding either, so both start on one edge.
  body: {
    display: "flex",
    flexDirection: "column",
    gap: space.s2,
    paddingBlockStart: space.s2,
    // The end of an opened record stays nearer to it than the next record.
    paddingBlockEnd: {
      default: space.s2,
      [LAST_OF_RECORD]: `calc(${space.s2} + ${layout.contentGap})`,
    },
  },
});

const ExpandedContext = createContext(false);

// It opens part of something that already has a title, so it stays below a panel's level 2.
const useDisclosureLevel = () => Math.max(useHeadingLevel(), 3);

export type DisclosureProps = ComponentPropsWithRef<
  typeof BaseCollapsible.Root
> &
  (
    | {
        summary: Exclude<ReactNode, undefined>;
        actions?: ReactNode;
        notice?: ReactNode;
        keepMounted?: boolean;
        triggerRef?: Ref<HTMLButtonElement>;
      }
    | {
        summary?: never;
        actions?: never;
        notice?: never;
        keepMounted?: never;
        triggerRef?: never;
      }
  );

function DisclosureRoot({
  summary,
  actions,
  notice,
  triggerRef,
  keepMounted,
  children,
  className,
  open,
  defaultOpen = false,
  onOpenChange,
  ...props
}: DisclosureProps) {
  const [uncontrolled, setUncontrolled] = useState(defaultOpen);
  const expanded = open ?? uncontrolled;
  return (
    <ExpandedContext value={expanded}>
      <BaseCollapsible.Root
        data-slot="disclosure"
        data-expanded={expanded ? "" : undefined}
        {...props}
        open={expanded}
        onOpenChange={(next, details) => {
          if (open === undefined) setUncontrolled(next);
          onOpenChange?.(next, details);
        }}
        className={composeClassName(
          stylex.props(styles.root).className,
          className,
        )}
      >
        {summary === undefined ? (
          children
        ) : (
          <>
            <div {...stylex.props(styles.bar)}>
              <DisclosureHeading {...stylex.props(styles.lead)}>
                <DisclosureTrigger ref={triggerRef}>
                  {summary}
                  <DisclosureIndicator />
                </DisclosureTrigger>
              </DisclosureHeading>
              {actions && (
                <div {...stylex.props(styles.actions)}>{actions}</div>
              )}
            </div>
            {notice && (
              <div {...stylex.props(styles.notice)}>
                <SurfaceContext value>{notice}</SurfaceContext>
              </div>
            )}
            <DisclosureContent keepMounted={keepMounted}>
              <div {...stylex.props(styles.body)}>
                <DetailContext value>{children}</DetailContext>
              </div>
            </DisclosureContent>
          </>
        )}
      </BaseCollapsible.Root>
    </ExpandedContext>
  );
}

function DisclosureHeading({
  className,
  ...props
}: ComponentPropsWithRef<"h3">) {
  const isDetail = use(DetailContext);
  const Heading = `h${useDisclosureLevel()}` as "h3";
  return (
    <Heading
      data-slot="disclosure-heading"
      {...props}
      className={clsx(
        stylex.props(styles.heading, isDetail && styles.detail).className,
        className,
      )}
    />
  );
}

function DisclosureTrigger({
  className,
  ...props
}: ComponentPropsWithRef<typeof BaseCollapsible.Trigger>) {
  return (
    <BaseCollapsible.Trigger
      data-slot="disclosure-trigger"
      {...props}
      className={
        props.render
          ? className
          : composeClassName(
              ({ disabled }) =>
                stylex.props(
                  styles.trigger,
                  controlStyles.ringOutside,
                  disabled && controlStyles.disabled,
                ).className,
              className,
            )
      }
    />
  );
}

function DisclosureContent({
  className,
  children,
  ...props
}: ComponentPropsWithRef<typeof BaseCollapsible.Panel>) {
  const level = useDisclosureLevel();
  return (
    <BaseCollapsible.Panel
      data-slot="disclosure-content"
      {...props}
      className={composeClassName(
        // Base UI measures the open height after open becomes false, before ending.
        ({ transitionStatus }) =>
          stylex.props(
            styles.content,
            (transitionStatus === "starting" ||
              transitionStatus === "ending") &&
              styles.collapsed,
          ).className,
        className,
      )}
    >
      <HeadingLevel value={level + 1}>{children}</HeadingLevel>
    </BaseCollapsible.Panel>
  );
}

function DisclosureIndicator({
  className,
  expanded: own,
  ...props
}: Omit<ComponentPropsWithRef<"svg">, "children"> & {
  /** For a fold that is no `Disclosure`. */
  expanded?: boolean;
}) {
  const inherited = use(ExpandedContext);
  const expanded = own ?? inherited;
  return (
    <Icon
      glyph={ChevronDown}
      {...props}
      className={clsx(
        stylex.props(styles.indicator, expanded && styles.turned).className,
        className,
      )}
    />
  );
}

export const Disclosure = Object.assign(DisclosureRoot, {
  Heading: DisclosureHeading,
  Trigger: DisclosureTrigger,
  Content: DisclosureContent,
  Indicator: DisclosureIndicator,
});
