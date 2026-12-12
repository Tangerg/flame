import * as stylex from "@stylexjs/stylex";
import { Children, type ReactNode, type Ref, useId, useState } from "react";
import { Button, ContentVisibility, Tooltip, vocab } from "@flame/ui";
import { color, font, space, type, weight } from "@flame/ui/tokens.stylex";
import { Icon } from "@/ui/index";

const styles = stylex.create({
  header: {
    display: "flex",
    alignItems: "center",
    justifyContent: "space-between",
    gap: space.s2,
    minHeight: "var(--control-height-sm)",
    paddingInlineEnd: space.s1,
  },
  heading: {
    minWidth: 0,
    margin: 0,
    fontFamily: font.sans,
    fontWeight: weight.medium,
    color: color.muted,
  },
  plain: { paddingInlineStart: space.s2 },
  trigger: { paddingInline: space.s2, borderWidth: 0, color: color.muted },
  count: { fontVariantNumeric: "tabular-nums", flexShrink: 0 },
  content: { paddingBlockStart: space.s1 },
});

export function CollectionSection({
  title,
  action,
  collapsible = false,
  defaultOpen = false,
  collapsedCount = 0,
  children,
}: {
  title: string;
  action?: {
    ref?: Ref<HTMLButtonElement>;
    label: string;
    showLabel: boolean;
    disabled: boolean;
    run(): void;
  };
  collapsible?: boolean;
  defaultOpen?: boolean;
  collapsedCount?: number;
  children?: ReactNode;
}) {
  const contentId = useId();
  const [open, setOpen] = useState(defaultOpen);
  const hasContent = Children.toArray(children).length > 0;
  const toggles = collapsible && hasContent;
  const expanded = !toggles || open;

  return (
    <>
      <div {...stylex.props(styles.header)}>
        <h2 {...stylex.props(styles.heading, !toggles && styles.plain, type.uiXs)}>
          {toggles ? (
            <Button
              aria-expanded={open}
              aria-controls={contentId}
              onClick={() => setOpen((value) => !value)}
              variant="ghost"
              size="sm"
              {...stylex.props([styles.trigger, type.uiXs])}
            >
              <span {...stylex.props(vocab.truncate)}>{title}</span>
              {!open && collapsedCount > 0 && (
                <span {...stylex.props(styles.count)}>{collapsedCount}</span>
              )}
              <Icon name={open ? "chevron-down" : "chevron-right"} size="xs" />
            </Button>
          ) : (
            title
          )}
        </h2>
        {action && (
          <Tooltip disabled={action.showLabel || action.disabled}>
            <Button
              ref={action.ref}
              aria-label={action.label}
              disabled={action.disabled}
              onClick={action.run}
              variant="ghost"
              size="sm"
              isIconOnly={!action.showLabel}
            >
              <Icon name="plus" size="xs" />
              {action.showLabel && action.label}
            </Button>
            <Tooltip.Content>{action.label}</Tooltip.Content>
          </Tooltip>
        )}
      </div>
      {hasContent && (
        <div id={contentId} hidden={!expanded} {...stylex.props(styles.content)}>
          <ContentVisibility visible={expanded}>{children}</ContentVisibility>
        </div>
      )}
    </>
  );
}
