import { Drawer as BaseDrawer } from "@base-ui/react/drawer";
import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import { useRef, type ReactElement, type ReactNode } from "react";
import { ContentVisibility } from "../content-visibility";
import { controlStyles } from "../control.styles";
import { isImeKey } from "../keyboard";

const styles = stylex.create({
  layer: {
    "@layer components": {
      position: "relative",
      zIndex: "calc(var(--layer-chrome-control, 20) + 1)",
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
        default:
          "opacity var(--dur-drawer, 200ms) var(--ease-drawer, ease-out)",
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
      borderStartEndRadius: "var(--app-island-radius, var(--radius-xl))",
      borderEndEndRadius: "var(--app-island-radius, var(--radius-xl))",
      backgroundColor: "var(--app-drawer-surface, var(--surface))",
      boxShadow: "var(--overlay-shadow)",
      overflow: "clip",
      pointerEvents: "auto",
      touchAction: "pan-y",
      translate: {
        default: "min(0px, var(--drawer-swipe-movement-x, 0px)) 0",
        ":is([data-starting-style], [data-ending-style])": "-100% 0",
      },
      transition: {
        default:
          "translate var(--dur-drawer, 200ms) var(--ease-drawer, ease-out)",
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
  className?: string;
  children: ReactNode;
}

export function Drawer({
  label,
  open,
  onOpenChange,
  trigger,
  closeButton,
  controlClassName,
  className,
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
          {...stylex.props(
            styles.screen,
            styles.backdrop,
            controlStyles.reduceTransition,
          )}
        />
        <BaseDrawer.Viewport {...stylex.props(styles.screen, styles.viewport)}>
          <BaseDrawer.Popup
            ref={popup}
            className={clsx(
              stylex.props(styles.panel, controlStyles.reduceTransition)
                .className,
              className,
            )}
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
              {children}
            </ContentVisibility>
          </BaseDrawer.Popup>
        </BaseDrawer.Viewport>
      </BaseDrawer.Portal>
    </BaseDrawer.Root>
  );
}
