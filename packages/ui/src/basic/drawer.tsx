import { Drawer as BaseDrawer } from "@base-ui/react/drawer";
import * as stylex from "@stylexjs/stylex";
import { useRef, type ReactElement, type ReactNode } from "react";
import { ContentVisibility } from "../content-visibility";
import { isImeKey } from "../keyboard";
import { OverlayContent } from "../surface-context";
import { radius, surface } from "../tokens.stylex";

const styles = stylex.create({
  layer: {
    "@layer components": {
      position: "relative",
      zIndex: "var(--layer-drawer)",
    },
  },
  screen: { "@layer components": { position: "fixed", inset: 0 } },
  viewport: { "@layer components": { pointerEvents: "none" } },
  backdrop: {
    "@layer components": {
      backgroundColor: "var(--backdrop)",
      opacity: {
        default: "calc(1 - var(--drawer-swipe-progress, 0))",
        ":is([data-starting-style], [data-ending-style])": 0,
      },
      transition: {
        default: "opacity var(--dur-drawer) var(--ease-drawer)",
        ":is([data-closed])": "none",
      },
    },
  },
  panel: {
    "@layer components": {
      position: "absolute",
      insetBlock: 0,
      insetInlineStart: 0,
      width: "min(20rem, calc(100% - 3rem))",
      borderStartEndRadius: radius.floatingPanel,
      borderEndEndRadius: radius.floatingPanel,
      backgroundColor: surface.overlay,
      boxShadow: "var(--overlay-shadow)",
      overflow: "clip",
      pointerEvents: "auto",
      touchAction: "pan-y",
      translate: {
        default: "min(0px, var(--drawer-swipe-movement-x, 0px)) 0",
        ":is([data-starting-style], [data-ending-style])": "-100% 0",
      },
      transition: {
        default: "translate var(--dur-drawer) var(--ease-drawer)",
        ":is([data-swiping], [data-closed])": "none",
      },
    },
  },
});

interface DrawerProps {
  label: string;
  open: boolean;
  onOpenChange(open: boolean): void;
  trigger: ReactElement | null;
  closeButton: ReactElement;
  controlClassName?: string;
  children: ReactNode;
}

export function Drawer({
  label,
  open,
  onOpenChange,
  trigger,
  closeButton,
  controlClassName,
  children,
}: DrawerProps) {
  const opener = useRef<HTMLButtonElement>(null);
  const close = useRef<HTMLButtonElement>(null);
  const popup = useRef<HTMLDivElement>(null);
  return (
    <BaseDrawer.Root
      open={open}
      swipeDirection="left"
      onOpenChange={(next, details) => {
        if (details.reason === "escape-key" && isImeKey(details.event)) {
          details.cancel();
          return;
        }
        onOpenChange(next);
      }}
    >
      {trigger && (
        <div className={controlClassName}>
          <BaseDrawer.Trigger ref={opener} render={trigger} />
        </div>
      )}
      <BaseDrawer.Portal {...stylex.props(styles.layer)} keepMounted>
        <BaseDrawer.Backdrop
          {...stylex.props(styles.screen, styles.backdrop)}
        />
        <BaseDrawer.Viewport {...stylex.props(styles.screen, styles.viewport)}>
          <BaseDrawer.Popup
            ref={popup}
            {...stylex.props(styles.panel)}
            aria-label={label}
            initialFocus={close}
            finalFocus={() => {
              const control = opener.current;
              if (!control) return false;
              const doc = control.ownerDocument;
              const active = doc.activeElement;
              return active === doc.body || popup.current?.contains(active)
                ? control
                : false;
            }}
          >
            <div className={controlClassName}>
              <BaseDrawer.Close ref={close} render={closeButton} />
            </div>
            <ContentVisibility visible={open} fallbackFocus={opener}>
              <OverlayContent>{children}</OverlayContent>
            </ContentVisibility>
          </BaseDrawer.Popup>
        </BaseDrawer.Viewport>
      </BaseDrawer.Portal>
    </BaseDrawer.Root>
  );
}
