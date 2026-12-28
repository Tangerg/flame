import { Plus } from "@flame/icons/react";
import { NavGroup, type NavAction } from "@flame/ui";
import type { ReactNode } from "react";
import { useT } from "@/lib/i18n/index";
import { type Section, useSidebar } from "./SidebarProvider";

export function CollectionSection({
  section,
  action,
  collapsedCount,
  children,
}: {
  section: Section;
  action?: Omit<NavAction, "icon">;
  collapsedCount?: number;
  children?: ReactNode;
}) {
  const t = useT();
  const { expanded, toggle } = useSidebar();
  return (
    <NavGroup
      label={t(`workIndex.section.${section}`)}
      open={expanded.has(section)}
      onOpenChange={() => toggle(section)}
      count={collapsedCount}
      action={action && { ...action, icon: Plus }}
    >
      {children}
    </NavGroup>
  );
}
