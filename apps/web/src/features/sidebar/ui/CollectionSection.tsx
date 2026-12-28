import * as stylex from "@stylexjs/stylex";
import { Children, type ReactNode, type Ref, useId } from "react";
import { useT } from "@/lib/i18n/index";
import { type Section, useSidebar } from "./SidebarProvider";
import { actionVisibility, Button, ContentVisibility, Disclosure, Tooltip } from "@flame/ui";
import { Icon } from "@/ui/index";
import { AgentRow, AgentWorkIndexHeading } from "@/ui/agent/index";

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
  const { expanded, toggle } = useSidebar();
  const open = expanded.has(section);
  const hasContent = Children.toArray(children).length > 0;
  if (!hasContent && action) {
    return (
      <AgentRow ref={action.ref} icon="plus" disabled={action.disabled} onClick={action.run}>
        {action.label}
      </AgentRow>
    );
  }
  if (!hasContent) return null;

  return (
    <Disclosure open={open}>
      <AgentWorkIndexHeading
        open={open}
        controls={contentId}
        count={!open && collapsedCount > 0 ? collapsedCount : undefined}
        onToggle={() => toggle(section)}
        action={
          action && (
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
                {...stylex.props(actionVisibility.shown)}
              >
                <Icon name="plus" size="sm" />
              </Button>
              <Tooltip.Content>{action.label}</Tooltip.Content>
            </Tooltip>
          )
        }
      >
        {t(`workIndex.section.${section}`)}
      </AgentWorkIndexHeading>
      <Disclosure.Content id={contentId} keepMounted inert={!open}>
        <ContentVisibility visible={open}>{children}</ContentVisibility>
      </Disclosure.Content>
    </Disclosure>
  );
}
