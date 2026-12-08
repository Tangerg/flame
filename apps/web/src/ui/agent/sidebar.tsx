import { Drawer } from "@base-ui/react/drawer";
import { ContentVisibility, isImeKey, Button, Tooltip, Icon } from "@flame/ui";
import { type ReactNode, useRef } from "react";
import { iconGlyph } from "@/ui/icons/index";

export function AgentSidebar({ label, children }: { label: string; children: ReactNode }) {
  return (
    <aside aria-label={label} className="agent-drawer" tabIndex={-1} data-focus-inset="">
      <div className="agent-drawer-surface">{children}</div>
    </aside>
  );
}

export function AgentCompactSidebar({
  label,
  open,
  covered,
  expandLabel,
  collapseLabel,
  onOpenChange,
  children,
}: {
  label: string;
  open: boolean;
  covered: boolean;
  expandLabel: string;
  collapseLabel: string;
  onOpenChange(open: boolean): void;
  children: ReactNode;
}) {
  const trigger = useRef<HTMLButtonElement>(null);
  const close = useRef<HTMLButtonElement>(null);
  const popup = useRef<HTMLDivElement>(null);
  return (
    <Drawer.Root
      open={open && !covered}
      swipeDirection="left"
      onOpenChange={(next, details) => {
        if (details.reason === "escape-key" && isImeKey(details.event)) {
          details.cancel();
          return;
        }
        onOpenChange(next);
      }}
    >
      {!covered && (
        <div className="agent-window-sidebar-control">
          <Drawer.Trigger
            ref={trigger}
            render={
              <Button aria-label={expandLabel} variant="ghost" isIconOnly size="sm">
                <Icon glyph={iconGlyph("panel-l")} size="sm" />
              </Button>
            }
          />
        </div>
      )}
      <Drawer.Portal className="agent-compact-drawer-layer" keepMounted>
        <Drawer.Backdrop className="agent-compact-drawer-backdrop" />
        <Drawer.Viewport className="agent-compact-drawer-viewport">
          <Drawer.Popup
            ref={popup}
            className="agent-compact-drawer"
            aria-label={label}
            initialFocus={close}
            finalFocus={() => {
              const control = trigger.current;
              if (!control) return false;
              const doc = control.ownerDocument;
              const active = doc.activeElement;
              return active === doc.body || popup.current?.contains(active) ? control : false;
            }}
          >
            <div className="agent-window-sidebar-control">
              <Drawer.Close
                ref={close}
                render={
                  <Button aria-label={collapseLabel} variant="ghost" isIconOnly size="sm">
                    <Icon glyph={iconGlyph("x")} size="sm" />
                  </Button>
                }
              />
            </div>
            <ContentVisibility visible={open && !covered} fallbackFocus={trigger}>
              <AgentSidebar label={label}>{children}</AgentSidebar>
            </ContentVisibility>
          </Drawer.Popup>
        </Drawer.Viewport>
      </Drawer.Portal>
    </Drawer.Root>
  );
}
