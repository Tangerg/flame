import { ChevronDown } from "@flame/icons/react";
import { Collapsible as BaseCollapsible } from "@base-ui/react/collapsible";
import * as stylex from "@stylexjs/stylex";
import {
  createContext,
  use,
  useState,
  type ComponentProps,
  type ComponentPropsWithRef,
  type ReactElement,
  type ReactNode,
  type Ref,
} from "react";
import { clsx } from "clsx";
import { composeClassName } from "../class-name";
import { controlStyles } from "../control.styles";
import { HeadingLevel, useHeadingLevel } from "../heading-level";
import { ButtonPrimitive, type ButtonPrimitiveProps } from "./button-primitive";
import { Icon } from "./font-scale";
import { RowEnd, type RowEndProps } from "./row-end";
import { DetailContext } from "../surface-context";
import { vocab } from "../vocabulary";
import {
  color,
  fontSize,
  layout,
  motion,
  space,
  type,
  weight,
} from "../tokens.stylex";

const styles = stylex.create({
  root: { "@layer components": { position: "relative" } },
  quiet: { "@layer components": { color: color.muted } },
  bar: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    gap: layout.controlGap,
  },
  lead: { flex: "1 1 12rem" },
  words: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    columnGap: space.s2,
    minWidth: 0,
  },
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
        default: color.foregroundFaint,
        ":hover": { default: null, "@media (hover: hover)": color.foreground },
      },
      display: "flex",
      flex: 1,
      alignItems: "center",
      gap: space.s1,
      minWidth: 0,
      paddingBlock: space.s1,
      color: {
        default: "inherit",
        ":hover": { default: null, "@media (hover: hover)": color.foreground },
      },
      textAlign: "start",
      overflowWrap: "anywhere",
      cursor: "var(--cursor-interactive)",
    },
  },
  indicator: {
    "@layer components": {
      color: `var(--indicator, ${color.foregroundFaint})`,
      transitionProperty: "rotate, color",
      transitionDuration: `${motion.fast}, ${motion.color}`,
      transitionTimingFunction: motion.easeState,
    },
  },
  leading: { "@layer components": { color: "inherit" } },
  folded: { "@layer components": { rotate: "-90deg" } },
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
    paddingBlock: space.s2,
  },
});

const ExpandedContext = createContext(false);

// It opens part of something that already has a title, so it stays below a panel's level 2.
const useDisclosureLevel = () => Math.max(useHeadingLevel(), 3);

export type DisclosureProps = ComponentPropsWithRef<"div"> & {
  open?: boolean;
  defaultOpen?: boolean;
  onOpenChange?(open: boolean): void;
  disabled?: boolean;
  /** Adds no element around its parts, for those that are rows of a table. */
  unframed?: boolean;
} & (
    | (Pick<RowEndProps, "controls"> & {
        summary: Exclude<ReactNode, undefined>;
        /** As quiet as in an opened record, for what tells more about the lines above it. */
        detail?: boolean;
        keepMounted?: boolean;
        triggerRef?: Ref<HTMLButtonElement>;
      })
    | {
        summary?: never;
        detail?: never;
        controls?: never;
        keepMounted?: never;
        triggerRef?: never;
      }
  );

function DisclosureRoot({
  summary,
  detail = false,
  controls,
  triggerRef,
  keepMounted,
  children,
  className,
  open,
  defaultOpen = false,
  onOpenChange,
  unframed,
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
        onOpenChange={(next) => {
          if (open === undefined) setUncontrolled(next);
          onOpenChange?.(next);
        }}
        className={clsx(
          stylex.props(styles.root, detail && [styles.quiet, type.uiSm])
            .className,
          className,
        )}
        render={unframed ? ({ children: parts }) => <>{parts}</> : undefined}
      >
        {summary === undefined ? (
          children
        ) : (
          <>
            <div {...stylex.props(styles.bar)}>
              <DisclosureHeading detail={detail} {...stylex.props(styles.lead)}>
                <DisclosureButton ref={triggerRef}>
                  <span {...stylex.props(styles.words)}>{summary}</span>
                  <span {...stylex.props(vocab.firstLine)}>
                    <DisclosureIndicator />
                  </span>
                </DisclosureButton>
              </DisclosureHeading>
              <RowEnd controls={controls} />
            </div>
            <DisclosureContent keepMounted={keepMounted}>
              <div {...stylex.props(styles.body)}>{children}</div>
            </DisclosureContent>
          </>
        )}
      </BaseCollapsible.Root>
    </ExpandedContext>
  );
}

function DisclosureHeading({
  detail,
  className,
  ...props
}: ComponentPropsWithRef<"h3"> & Pick<DisclosureProps, "detail">) {
  const inDetail = use(DetailContext);
  const Heading = `h${useDisclosureLevel()}` as "h3";
  return (
    <Heading
      data-slot="disclosure-heading"
      {...props}
      className={clsx(
        stylex.props(styles.heading, (detail || inDetail) && styles.detail)
          .className,
        className,
      )}
    />
  );
}

/** Holds the control that opens the `Disclosure.Content`. */
function DisclosureTrigger({ children, ...props }: { children: ReactElement }) {
  return (
    <BaseCollapsible.Trigger
      data-slot="disclosure-trigger"
      {...props}
      render={children}
    />
  );
}

/** The trigger in the usual look of a fold. */
function DisclosureButton({ className, ...props }: ButtonPrimitiveProps) {
  return (
    <DisclosureTrigger>
      <ButtonPrimitive
        {...props}
        className={clsx(
          stylex.props(styles.trigger, controlStyles.ringOutside).className,
          className,
        )}
      />
    </DisclosureTrigger>
  );
}

function DisclosureContent({
  className,
  children,
  ...props
}: ComponentPropsWithRef<"div"> & {
  /** Keeps what stands in it while it is closed. */
  keepMounted?: boolean;
}) {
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
      <HeadingLevel value={level + 1}>
        <DetailContext value>{children}</DetailContext>
      </HeadingLevel>
    </BaseCollapsible.Panel>
  );
}

/** The mark of every fold. It points at what is folded away, and down at it once it is open. */
function DisclosureIndicator({
  expanded: own,
  leading,
  className,
  ...props
}: Omit<ComponentProps<typeof Icon>, "glyph"> & {
  /** For a fold that is no `Disclosure`. */
  expanded?: boolean;
  /** It stands where the icon would, instead of after the words. */
  leading?: boolean;
}) {
  const inherited = use(ExpandedContext);
  const expanded = own ?? inherited;
  return (
    <Icon
      glyph={ChevronDown}
      size="xs"
      {...props}
      className={clsx(
        stylex.props(
          styles.indicator,
          leading && styles.leading,
          !expanded && styles.folded,
        ).className,
        className,
      )}
    />
  );
}

export const Disclosure = Object.assign(DisclosureRoot, {
  Heading: DisclosureHeading,
  Trigger: DisclosureTrigger,
  Button: DisclosureButton,
  Content: DisclosureContent,
  Indicator: DisclosureIndicator,
});
