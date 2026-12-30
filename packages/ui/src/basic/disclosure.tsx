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
import { disclosureVariants } from "./disclosure.styles";
import { HeadingLevel, useHeadingLevel } from "../heading-level";
import { color, fontSize, layout, space, weight } from "../tokens.stylex";

const slots = disclosureVariants();

// One among the content of another, in a request, or below the text of a record
// is a detail of it, not its equal.
const DETAIL =
  ":is([data-slot='disclosure-body'] *, [data-slot='request'] *, [data-slot='record-list'] > * > :not(:first-child) > *)";

const styles = stylex.create({
  // What is said between the heading and the content stands clear of both.
  root: {
    marginBlock: {
      default: null,
      ":where(*) > [data-slot='notice']": space.s2,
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
  heading: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    gap: layout.controlGap,
    minWidth: 0,
    margin: 0,
    fontSize: { default: "inherit", [DETAIL]: fontSize.uiSm },
    lineHeight: "inherit",
    color: { default: null, [DETAIL]: color.muted },
    fontWeight: { default: weight.medium, [DETAIL]: weight.regular },
  },
  trigger: {
    display: "flex",
    flex: 1,
    alignItems: "center",
    gap: space.s2,
    minWidth: 0,
    paddingBlock: space.s1,
    textAlign: "start",
    overflowWrap: "anywhere",
    "--disclosure-indicator": {
      default: color.muted,
      ":hover": { default: null, "@media (hover: hover)": color.foreground },
    },
  },
  body: {
    display: "flex",
    flexDirection: "column",
    gap: space.s2,
    // The end of an opened record stays nearer to it than the next record.
    paddingBlockEnd: {
      default: null,
      ":is([data-slot='record-list'] > [data-slot='disclosure'] > * > * > *)":
        layout.contentGap,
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

// HeroUI marks expansion on the parts it styles; Base UI's Root owns it, so the root mirrors
// its state for the indicator and content.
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
          clsx(slots.base(), stylex.props(styles.root).className),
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
            {notice}
            <DisclosureContent keepMounted={keepMounted}>
              <DisclosureBody>{children}</DisclosureBody>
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
  const Heading = `h${useDisclosureLevel()}` as "h3";
  return (
    <Heading
      data-slot="disclosure-heading"
      {...props}
      className={clsx(
        slots.heading(),
        stylex.props(styles.heading).className,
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
              clsx(slots.trigger(), stylex.props(styles.trigger).className),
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
  const expanded = use(ExpandedContext);
  const level = useDisclosureLevel();
  return (
    <BaseCollapsible.Panel
      data-slot="disclosure-content"
      data-expanded={expanded ? "" : undefined}
      {...props}
      className={composeClassName(slots.content, className)}
    >
      <HeadingLevel value={level + 1}>{children}</HeadingLevel>
    </BaseCollapsible.Panel>
  );
}

function DisclosureBody({
  children,
  className,
  ...props
}: ComponentPropsWithRef<"div">) {
  return (
    <div data-slot="disclosure-body" {...props} className={slots.body()}>
      <div className={clsx(stylex.props(styles.body).className, className)}>
        {children}
      </div>
    </div>
  );
}

function DisclosureIndicator({
  children,
  className,
  expanded: own,
  ...props
}: Omit<ComponentPropsWithRef<"svg">, "children"> & {
  children?: ReactNode;
  /** For a fold that is no `Disclosure`. */
  expanded?: boolean;
}) {
  const inherited = use(ExpandedContext);
  const expanded = own ?? inherited;
  const state = {
    "data-slot": "disclosure-indicator",
    "data-expanded": expanded ? "" : undefined,
  };
  if (children) {
    return (
      <span {...state} className={clsx(slots.indicator(expanded), className)}>
        {children}
      </span>
    );
  }
  return (
    <ChevronDown
      {...state}
      {...props}
      className={clsx(slots.indicator(expanded), className)}
    />
  );
}

export const Disclosure = Object.assign(DisclosureRoot, {
  Root: DisclosureRoot,
  Heading: DisclosureHeading,
  Trigger: DisclosureTrigger,
  Content: DisclosureContent,
  Body: DisclosureBody,
  Indicator: DisclosureIndicator,
});
