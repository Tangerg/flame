import * as stylex from "@stylexjs/stylex";
import {
  useCallback,
  useLayoutEffect,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { Toast } from "@base-ui/react/toast";
import { X } from "@flame/icons/react";
import { Button } from "./button";
import { Icon } from "./font-scale";
import {
  color,
  font,
  motion,
  radius,
  space,
  surface,
  type as typeStep,
  weight,
} from "./tokens.stylex";

interface ToastMessage {
  id?: string;
  title: string;
  description?: string;
  type: "info" | "warn" | "error" | "success";
  persistent?: boolean;
  action?: { label: string; run(): void };
}

export function ToastProvider({ children }: { children: ReactNode }) {
  return (
    <Toast.Provider timeout={4000} limit={Infinity}>
      {children}
    </Toast.Provider>
  );
}

export function useToastsPresent(): boolean {
  return Toast.useToastManager().toasts.length > 0;
}

export function useToast() {
  const { add, close } = Toast.useToastManager();
  return useCallback(
    ({ action, persistent, ...message }: ToastMessage) => {
      const id = add({
        ...message,
        timeout: persistent ? 0 : undefined,
        actionProps: action && {
          children: action.label,
          onClick() {
            action.run();
            close(id);
          },
        },
      });
      return id;
    },
    [add, close],
  );
}

const TOAST_WIDTH = "356px";
const BAND_TOP = "var(--notification-top, var(--surface-header-height, 0px))";
const BAND_BOTTOM = "var(--notification-bottom, 0px)";
const BAND_HEIGHT = `calc(100dvh - ${BAND_TOP} - ${BAND_BOTTOM})`;
const VERTICAL_GUTTER = `min(var(--notification-gutter, 1rem), max(0px, calc((${BAND_HEIGHT} - var(--notification-min-reading-height, 4rem)) / 2)))`;

const styles = stylex.create({
  frame: {
    position: "fixed",
    insetInlineEnd: "var(--notification-gutter, 1rem)",
    bottom: `calc(${BAND_BOTTOM} + ${VERTICAL_GUTTER})`,
    zIndex: "var(--layer-notification, 40)",
    width: `min(calc(${TOAST_WIDTH} + 2 * var(--notification-list-padding, 0.5rem)), calc(100% - 2 * var(--notification-gutter, 1rem)))`,
    pointerEvents: "none",
  },
  list: {
    outline: { default: null, ":focus-visible": "var(--focus-ring)" },
    outlineOffset: "var(--focus-inset-offset)",
    position: "relative",
    display: "flex",
    flexDirection: "column",
    gap: space.s2,
    width: "100%",
    maxHeight: `max(0px, calc(${BAND_HEIGHT} - 2 * ${VERTICAL_GUTTER}))`,
    margin: 0,
    padding: "var(--notification-list-padding, 0.5rem)",
    overscrollBehavior: "contain",
    listStyleType: "none",
  },
  // A scroller would cut the shadows of its messages, so the list is one only when it has to be.
  scroller: { overflowY: "auto", pointerEvents: "auto" },
  item: { minWidth: 0, flexShrink: 0 },
  toast: {
    position: "relative",
    pointerEvents: "auto",
    padding: "var(--notification-toast-padding, 1rem)",
    borderRadius: radius.floatingPanel,
    borderWidth: 0,
    backgroundColor: surface.card,
    color: color.foreground,
    fontFamily: font.sans,
    boxShadow: "var(--overlay-shadow)",
    transform:
      "translate(var(--toast-swipe-movement-x, 0px), var(--toast-swipe-movement-y, 0px))",
    opacity: {
      default: 1,
      ":is([data-starting-style], [data-ending-style])": 0,
    },
    transitionProperty: "opacity",
    transitionDuration: motion.fast,
    transitionTimingFunction: motion.easeState,
  },
  content: { display: "flex", alignItems: "start", gap: space.s2, minWidth: 0 },
  text: {
    flex: 1,
    minWidth: 0,
    // The first line reads level with the dismiss button.
    paddingBlockStart: "max(0px, (var(--control-height-sm, 2rem) - 1lh) / 2)",
    overflowWrap: "anywhere",
  },
  title: { fontWeight: weight.medium },
  description: {
    marginBlockStart: space.s1,
    color: color.muted,
    whiteSpace: "pre-wrap",
  },
  action: { marginBlockStart: space.s2 },
});

export function Toaster({
  container,
  label,
  dismissLabel,
}: {
  container?: HTMLElement | null;
  label: string;
  dismissLabel: string;
}) {
  const listRef = useRef<HTMLOListElement>(null);
  const { toasts } = Toast.useToastManager();
  const newestId = toasts[0]?.id;
  const [scrolls, setScrolls] = useState(false);
  useLayoutEffect(() => {
    const list = listRef.current;
    if (!list) return;
    const measure = () => setScrolls(list.scrollHeight > list.clientHeight + 1);
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(list);
    return () => observer.disconnect();
  }, [toasts]);
  useLayoutEffect(() => {
    const list = listRef.current;
    if (newestId === undefined || !list) return;
    if (
      list.matches(":hover") ||
      list.contains(list.ownerDocument.activeElement)
    )
      return;
    list.scrollTop = 0;
  }, [newestId]);

  return (
    <Toast.Portal container={container}>
      <Toast.Viewport aria-label={label} {...stylex.props(styles.frame)}>
        {/* An empty padded list would still catch pointer input and hold a tab stop. */}
        {toasts.length > 0 && (
          <ol
            ref={listRef}
            // The keyboard can scroll the messages without reaching for their buttons.
            tabIndex={scrolls ? 0 : undefined}
            aria-label={label}
            {...stylex.props(styles.list, scrolls && styles.scroller)}
          >
            {toasts.map((toast) => (
              <li key={toast.id} {...stylex.props(styles.item)}>
                <Toast.Root
                  data-slot="notification-toast"
                  toast={toast}
                  {...stylex.props(styles.toast)}
                >
                  <Toast.Content {...stylex.props(styles.content)}>
                    <div {...stylex.props(styles.text, typeStep.uiMd)}>
                      <Toast.Title
                        {...stylex.props(styles.title, typeStep.uiMd)}
                      />
                      <Toast.Description
                        {...stylex.props(styles.description, typeStep.uiMd)}
                      />
                      <Toast.Action
                        tabIndex={0}
                        render={<Button variant="tertiary" size="sm" />}
                        {...stylex.props(styles.action)}
                      />
                    </div>
                    <Toast.Close
                      aria-hidden={false}
                      tabIndex={0}
                      render={
                        <Button
                          aria-label={dismissLabel}
                          variant="ghost"
                          isIconOnly
                          size="sm"
                        >
                          <Icon glyph={X} size="xs" />
                        </Button>
                      }
                    />
                  </Toast.Content>
                </Toast.Root>
              </li>
            ))}
          </ol>
        )}
      </Toast.Viewport>
    </Toast.Portal>
  );
}
