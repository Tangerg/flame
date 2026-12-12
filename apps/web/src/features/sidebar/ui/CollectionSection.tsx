import * as stylex from "@stylexjs/stylex";
import { Children, type ReactNode, type Ref, useId, useState } from "react";
import { Button, ContentVisibility, Tooltip, vocab } from "@flame/ui";
import { color, font, space, type, weight } from "@flame/ui/tokens.stylex";
import { Icon, type IconName } from "@/ui/index";
import { AgentRow } from "@/ui/agent/index";

const styles = stylex.create({
  header: {
    display: "flex",
    alignItems: "center",
    justifyContent: "space-between",
    gap: space.s1,
    minHeight: "max(var(--density-row-height), var(--control-target-min))",
    paddingInlineEnd: space.s1,
  },
  heading: {
    minWidth: 0,
    flex: 1,
    margin: 0,
    fontFamily: font.sans,
    fontWeight: weight.medium,
    color: color.muted,
  },
  label: {
    display: "flex",
    alignItems: "center",
    gap: "var(--density-row-gap)",
    paddingInline: space.s2,
    textAlign: "start",
  },
  trigger: { fontWeight: weight.medium },
  count: { fontVariantNumeric: "tabular-nums", flexShrink: 0 },
  content: { paddingBlockStart: space.s1 },
});

export function CollectionSection({
  title,
  icon,
  reveal,
  action,
  collapsible = false,
  defaultOpen = false,
  collapsedCount = 0,
  children,
}: {
  title: string;
  icon: IconName;
  reveal?: string;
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
  const [open, setOpen] = useState(defaultOpen || Boolean(reveal));
  const [previous, setPrevious] = useState(reveal);
  if (previous !== reveal) {
    setPrevious(reveal);
    if (reveal) setOpen(true);
  }
  const hasContent = Children.toArray(children).length > 0;
  const toggles = collapsible && hasContent;
  const expanded = !toggles || open;

  return (
    <>
      <div {...stylex.props(styles.header)}>
        <h2 {...stylex.props(styles.heading, !toggles && styles.label, type.uiSm)}>
          {toggles ? (
            <AgentRow
              icon={icon}
              look="quiet"
              styles={[styles.trigger, type.uiSm]}
              aria-expanded={open}
              aria-controls={contentId}
              onClick={() => setOpen((value) => !value)}
              trailing={
                <span {...stylex.props(vocab.line)}>
                  {!open && collapsedCount > 0 && (
                    <span {...stylex.props(styles.count)}>{collapsedCount}</span>
                  )}
                  <Icon name={open ? "chevron-down" : "chevron-right"} size="xs" />
                </span>
              }
            >
              {title}
            </AgentRow>
          ) : (
            <>
              <Icon name={icon} size="md" {...stylex.props(vocab.hold)} />
              <span {...stylex.props(vocab.truncate)}>{title}</span>
            </>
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
