import * as stylex from "@stylexjs/stylex";
import { type ComponentPropsWithRef, type ReactNode, type Ref } from "react";
import { ChevronRight } from "@flame/icons/react";
import { Collapsible as CollapsiblePrimitive } from "@base-ui/react/collapsible";
import { Button } from "./button";
import { Icon } from "./font-scale";
import { layout, space, type, rowInset } from "./tokens.stylex";

const styles = stylex.create({
  root: {
    display: "grid",
    gridTemplateColumns: "minmax(0,1fr)",
    minWidth: 0,
  },
  header: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    columnGap: layout.contentGap,
    rowGap: layout.controlGap,
    minWidth: 0,
  },
  row: {
    paddingInline: rowInset.inline,
    paddingBlock: `var(--disclosure-row-padding, ${space.s3})`,
  },
  // Bleed toward the outer list edges while leaving room beside row actions.
  rowTrigger: {
    marginInlineStart: `calc(-1 * ${rowInset.inline})`,
    paddingInline: rowInset.inline,
    maxWidth: "none",
    borderWidth: 0,
    lineHeight: "inherit",
  },
  rowTriggerTrailingBleed: {
    marginInlineEnd: `calc(-1 * ${rowInset.inline})`,
  },
  trigger: {
    width: "auto",
    flexGrow: 1,
    flexShrink: 1,
    flexBasis: "auto",
    minWidth: 0,
    height: "auto",
    justifyContent: "flex-start",
    textAlign: "start",
    whiteSpace: "normal",
    overflowWrap: "anywhere",
    paddingBlock: space.s1,
    paddingInline: 0,
  },
  // A plain summary is text with a chevron on the column edge; a hover or open
  // fill would have to start at the chevron, so it only changes ink.
  plainTrigger: { backgroundColor: "transparent" },
  // The chevron drawing starts 6/16 into its box; pull it back so the stroke,
  // not the box, sits on the column edge the label's column starts from.
  leadGlyph: { marginInlineStart: "calc(var(--icon-xs, 12px) * -0.3125)" },
  // A row's trailing chevron ends its stroke, not its box, on the row's text edge.
  trailGlyph: { marginInlineEnd: "calc(var(--icon-xs, 12px) * -0.3125)" },
  glyph: {
    flexShrink: 0,
    transform: {
      default: "rotate(0deg)",
      ":dir(rtl)": "rotate(180deg)",
      ":is([data-panel-open] > *)": "rotate(90deg)",
      ":is([data-panel-open] > *):dir(rtl)": "rotate(90deg)",
    },
  },
  title: { minWidth: 0, flex: 1, overflowWrap: "anywhere" },
  content: {
    display: "grid",
    gridTemplateColumns: "minmax(0,1fr)",
    gap: layout.controlGap,
    paddingBlock: space.s3,
  },
  rowContent: {
    paddingBlockStart: space.s4,
    marginBlockStart: space.s2,
  },
  actions: {
    display: "flex",
    flex: "0 1 auto",
    minWidth: 0,
    maxWidth: "100%",
    alignItems: "center",
    flexWrap: "wrap",
    gap: layout.controlGap,
  },
});
export function Disclosure({
  title,
  label,
  triggerRef,
  children,
  open,
  defaultOpen,
  onOpenChange,
  keepMounted,
  variant = "plain",
  indicator = variant === "row" ? "trailing" : "leading",
  actions,
  "data-focused": focused,
  ...props
}: Omit<ComponentPropsWithRef<"section">, "title" | "onChange"> & {
  title: ReactNode;
  // Names the trigger when its visible title leans on the surrounding row, as in repeated lists.
  label?: string;
  triggerRef?: Ref<HTMLButtonElement>;
  open?: boolean;
  defaultOpen?: boolean;
  onOpenChange?: (open: boolean) => void;
  keepMounted?: boolean;
  variant?: "plain" | "row";
  indicator?: "leading" | "trailing";
  actions?: ReactNode;
  "data-focused"?: boolean;
}) {
  const leading = indicator === "leading";
  const chevron = (
    <Icon
      glyph={ChevronRight}
      size="xs"
      {...stylex.props(styles.glyph, leading ? styles.leadGlyph : styles.trailGlyph)}
    />
  );
  return (
    <CollapsiblePrimitive.Root
      open={open}
      defaultOpen={defaultOpen}
      onOpenChange={onOpenChange}
      render={
        <section
          {...props}
          data-focused={focused}
          {...stylex.props(styles.root, variant === "row" && styles.row)}
        />
      }
    >
      <div data-focus-unit="" {...stylex.props(styles.header)}>
        <CollapsiblePrimitive.Trigger
          ref={triggerRef}
          aria-label={label}
          render={
            <Button
              variant="ghost"
              size="sm"
              active={focused}
              press={variant === "row" ? "none" : undefined}
              styles={
                variant === "row"
                  ? [
                      styles.trigger,
                      styles.rowTrigger,
                      !actions && styles.rowTriggerTrailingBleed,
                    ]
                  : [styles.trigger, styles.plainTrigger]
              }
            />
          }
        >
          {leading && chevron}
          <span {...stylex.props(styles.title, type.uiSm)}>{title}</span>
          {!leading && chevron}
        </CollapsiblePrimitive.Trigger>
        {actions && <div {...stylex.props(styles.actions)}>{actions}</div>}
      </div>
      <CollapsiblePrimitive.Panel
        keepMounted={keepMounted}
        {...stylex.props(
          styles.content,
          variant === "row" && styles.rowContent,
          type.uiSm,
        )}
      >
        {children}
      </CollapsiblePrimitive.Panel>
    </CollapsiblePrimitive.Root>
  );
}
