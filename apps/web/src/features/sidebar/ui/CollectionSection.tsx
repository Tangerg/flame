import * as stylex from "@stylexjs/stylex";
import { Children, type ReactNode, type Ref, useId } from "react";
import { useT } from "@/lib/i18n/index";
import { type Section, useSidebar } from "./SidebarProvider";
import { Button, ContentVisibility, Tooltip } from "@flame/ui";
import { color, font, space, type, weight } from "@flame/ui/tokens.stylex";
import { Icon, reveal } from "@/ui/index";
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
  trigger: { fontWeight: weight.medium },
  disclosure: { display: "inline-flex", alignItems: "center", gap: space.s2 },
  count: { fontVariantNumeric: "tabular-nums", flexShrink: 0 },
  content: { paddingBlockStart: space.s1 },
});

export function CollectionSection({
  section,
  action,
  collapsedCount = 0,
  children,
}: {
  section: Section;
  action?: {
    ref?: Ref<HTMLButtonElement>;
    label: string;
    disabled: boolean;
    run(): void;
  };
  collapsedCount?: number;
  children?: ReactNode;
}) {
  const contentId = useId();
  const t = useT();
  const { expanded, toggle, view } = useSidebar();
  if (view !== "grouped" && (section === "projects" || section === "folders")) return null;
  const open = expanded.has(section);
  const hasContent = Children.toArray(children).length > 0;
  if (!hasContent && action) {
    return (
      <AgentRow
        ref={action.ref}
        icon="plus"
        look="quiet"
        disabled={action.disabled}
        onClick={action.run}
      >
        {action.label}
      </AgentRow>
    );
  }
  if (!hasContent) return null;

  return (
    <>
      <div {...stylex.props(styles.header, reveal.host)}>
        <h2 {...stylex.props(styles.heading, type.uiSm)}>
          <AgentRow
            look="quiet"
            styles={[styles.trigger, type.uiSm]}
            aria-expanded={open}
            aria-controls={contentId}
            onClick={() => toggle(section)}
            trailing={
              <span {...stylex.props(styles.disclosure)}>
                {!open && collapsedCount > 0 && (
                  <span {...stylex.props(styles.count)}>{collapsedCount}</span>
                )}
                <Icon name={open ? "chevron-down" : "chevron-right"} size="xs" />
              </span>
            }
          >
            {t(`workIndex.section.${section}`)}
          </AgentRow>
        </h2>
        {action && (
          <Tooltip disabled={action.disabled}>
            <Button
              ref={action.ref}
              aria-label={action.label}
              disabled={action.disabled}
              onClick={action.run}
              variant="ghost"
              size="sm"
              isIconOnly
              data-reveal="hover"
              {...stylex.props(reveal.shown)}
            >
              <Icon name="plus" size="sm" />
            </Button>
            <Tooltip.Content>{action.label}</Tooltip.Content>
          </Tooltip>
        )}
      </div>
      <div id={contentId} hidden={!open} {...stylex.props(styles.content)}>
        <ContentVisibility visible={open}>{children}</ContentVisibility>
      </div>
    </>
  );
}
