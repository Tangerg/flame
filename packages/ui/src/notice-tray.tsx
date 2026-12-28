import { Alert } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { AnimatePresence, motion, useIsPresent } from "motion/react";
import {
  useCallback,
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type ReactNode,
  type RefObject,
} from "react";
import { Button } from "./button";
import { useContentVisible } from "./content-visibility";
import { handoffFocus } from "./focus";
import { Icon, type IconGlyph } from "./font-scale";
import { useNoticeActionFocus, type NoticeCommand } from "./notice";
import { ScrollRegion } from "./scroll-region";
import { selectionDurationMs, useMotionDisabled } from "./selection-motion";
import { Spinner } from "./spinner";
import { color, radius, space, surface, type } from "./tokens.stylex";
import { vocab } from "./vocabulary";

const styles = stylex.create({
  viewport: {
    flexShrink: 0,
    maxHeight: "var(--notice-tray-limit, min(40dvh, 16rem))",
    paddingBlock: 0,
    scrollPaddingBlock: space.s0_5,
    overscrollBehavior: "contain",
  },
  tray: {
    display: "flex",
    flexDirection: "column",
    minWidth: 0,
    marginInline: radius.composer,
    overflow: "clip",
    borderTopLeftRadius: radius.card,
    borderTopRightRadius: radius.card,
    backgroundColor: `var(--notice-tray-background, ${surface.default})`,
    color: color.foreground,
    WebkitBackdropFilter: "var(--notice-tray-backdrop, none)",
    backdropFilter: "var(--notice-tray-backdrop, none)",
  },
  row: { display: "grid" },
  fold: { minWidth: 0, minHeight: 0, overflow: "clip" },
  notice: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    justifyContent: "space-between",
    minWidth: 0,
    gap: space.s1,
    paddingInline: space.s1,
    paddingBlock: space.s1,
  },
  state: {
    display: "flex",
    flexGrow: 1,
    flexBasis: "min(100%, 10rem)",
    alignItems: "center",
    minWidth: 0,
    minHeight: "var(--control-height-sm)",
    gap: space.s1_5,
    paddingInline: space.s2,
    color: color.muted,
  },
  text: { minWidth: 0, overflowWrap: "anywhere" },
  action: { minWidth: 0, maxWidth: "100%", marginInlineStart: "auto" },
});

export interface NoticeTrayProps {
  label: string;
  finalFocus?: RefObject<HTMLElement | null>;
  children: ReactNode;
}

function Tray({ label, finalFocus, children }: NoticeTrayProps) {
  const visible = useContentVisible();
  const viewport = useRef<HTMLDivElement>(null);
  const [occupied, setOccupied] = useState(false);
  useLayoutEffect(() => {
    const region = viewport.current;
    if (!region || !visible) return;
    const release = () => {
      if (!handoffFocus(region, finalFocus?.current))
        handoffFocus(
          region,
          region.parentElement?.closest<HTMLElement>('[role="region"]'),
        );
    };
    const measure = () => {
      const present = region.clientHeight > 0;
      if (!present) release();
      setOccupied(present);
    };
    const observer = new ResizeObserver(measure);
    observer.observe(region);
    measure();
    return () => {
      observer.disconnect();
      release();
    };
  }, [visible, finalFocus]);

  return (
    <ScrollRegion
      ref={viewport}
      label={label}
      data-slot="notice-tray"
      data-focus-inset=""
      aria-hidden={!occupied || undefined}
      tabIndex={occupied ? 0 : -1}
      styles={styles.viewport}
    >
      <div {...stylex.props(styles.tray)}>{children}</div>
    </ScrollRegion>
  );
}

interface RowProps {
  shown: boolean;
  onFocusExit?(): void;
  children: ReactNode;
}

function Fold({ children, onFocusExit }: Omit<RowProps, "shown">) {
  const present = useIsPresent();
  const still = useMotionDisabled();
  const onExit = useRef(onFocusExit);
  useLayoutEffect(() => {
    onExit.current = onFocusExit;
  }, [onFocusExit]);
  const retainFocus = useCallback((row: HTMLDivElement | null) => {
    if (!row) return;
    return () => {
      if (!row.contains(row.ownerDocument.activeElement)) return;
      onExit.current?.();
      handoffFocus(row, row.closest<HTMLElement>('[data-slot="notice-tray"]'));
    };
  }, []);

  return (
    <motion.div
      inert={!present}
      aria-hidden={!present || undefined}
      initial={{ gridTemplateRows: "0fr" }}
      animate={{ gridTemplateRows: "1fr" }}
      exit={{ gridTemplateRows: "0fr" }}
      transition={{
        duration: still ? 0 : selectionDurationMs("med") / 1000,
        ease: "easeOut",
      }}
      {...stylex.props(styles.row)}
    >
      <div
        ref={present ? retainFocus : undefined}
        {...stylex.props(styles.fold)}
      >
        {children}
      </div>
    </motion.div>
  );
}

function Row({ shown, ...props }: RowProps) {
  return (
    <AnimatePresence initial={false}>
      {shown && <Fold {...props} />}
    </AnimatePresence>
  );
}

interface TrayAction extends NoticeCommand {
  icon?: IconGlyph;
}

interface MessageProps {
  status?: "warning" | "danger" | "pending";
  icon?: IconGlyph;
  action?: TrayAction;
  children: ReactNode;
}

function Action({
  label,
  icon,
  message,
  ...props
}: TrayAction & { message: string }) {
  const ref = useNoticeActionFocus();
  return (
    <Button
      ref={ref}
      size="sm"
      variant="ghost"
      {...props}
      isIconOnly={!!icon}
      aria-label={icon ? label : undefined}
      aria-describedby={message}
    >
      {icon ? <Icon glyph={icon} size="sm" /> : label}
    </Button>
  );
}

function Message({ status, icon = Alert, action, children }: MessageProps) {
  const id = useId();
  return (
    <div data-slot="tray-notice" {...stylex.props(styles.notice)}>
      <span id={id} role="status" {...stylex.props(styles.state, type.uiSm)}>
        {status === "pending" ? (
          <Spinner color="current" size="sm" />
        ) : (
          <Icon
            glyph={icon}
            size="sm"
            {...stylex.props(
              vocab.hold,
              status === "warning" && vocab.warning,
              status === "danger" && vocab.danger,
            )}
          />
        )}
        <span {...stylex.props(styles.text)}>{children}</span>
      </span>
      {action && (
        <div {...stylex.props(styles.action)}>
          <Action {...action} message={id} />
        </div>
      )}
    </div>
  );
}

export interface NoticeTrayItemProps extends MessageProps {
  shown?: boolean;
}

function Item({ shown = true, ...props }: NoticeTrayItemProps) {
  return (
    <Row shown={shown}>
      <Message {...props} />
    </Row>
  );
}

export interface NoticeTrayEntry extends Omit<MessageProps, "children"> {
  id: string;
  message: ReactNode;
}

function List({ items }: { items: readonly NoticeTrayEntry[] }) {
  return (
    <AnimatePresence initial={false}>
      {items.map(({ id, message, ...props }) => (
        <Fold key={id}>
          <Message {...props}>{message}</Message>
        </Fold>
      ))}
    </AnimatePresence>
  );
}

export const NoticeTray = Object.assign(Tray, { Row, Item, List });
