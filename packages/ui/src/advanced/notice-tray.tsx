import { Alert, X } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { AnimatePresence, motion, useIsPresent } from "motion/react";
import {
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { Button } from "../basic/button";
import { useContentVisible } from "../content-visibility";
import { useFocusExit, handoffFocus } from "../focus";
import { Icon, type IconGlyph } from "../basic/font-scale";
import type { NoticeCommand } from "../basic/notice";
import { useNoticeActionFocus } from "../notice-focus";
import { onResize } from "../resize";
import { ScrollRegion } from "../basic/scroll-region";
import { themeTransition } from "../theme-motion";
import { Spinner } from "../basic/spinner";
import { color, radius, space, type } from "../tokens.stylex";
import { vocab } from "../vocabulary";

const styles = stylex.create({
  viewport: {
    flexShrink: 0,
    paddingBlock: 0,
    scrollPaddingBlock: space.s0_5,
    overscrollBehavior: "contain",
  },
  limit: (maxHeight: string) => ({ maxHeight }),
  tray: {
    display: "flex",
    flexDirection: "column",
    minWidth: 0,
    marginInline: radius.composer,
    overflow: "clip",
    borderTopLeftRadius: radius.card,
    borderTopRightRadius: radius.card,
    backgroundColor: "color-mix(in oklab, var(--default) 45%, transparent)",
    color: color.foreground,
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
  actions: {
    display: "flex",
    minWidth: 0,
    maxWidth: "100%",
    gap: space.s1,
    marginInlineStart: "auto",
  },
});

export interface NoticeTrayProps {
  label: string;
  /** Beyond it the notices scroll. */
  maxHeight?: string;
  children: ReactNode;
}

function Tray({
  label,
  maxHeight = "min(40dvh, 16rem)",
  children,
}: NoticeTrayProps) {
  const visible = useContentVisible();
  const viewport = useRef<HTMLDivElement>(null);
  const [occupied, setOccupied] = useState(false);
  useLayoutEffect(() => {
    const region = viewport.current;
    if (!region || !visible) return;
    const release = () => {
      handoffFocus(
        region,
        region.parentElement?.closest<HTMLElement>('[role="region"]'),
      );
    };
    let present: boolean | undefined;
    const stop = onResize([region], () => {
      const next = region.clientHeight > 0;
      if (next === present) return;
      present = next;
      return () => {
        if (!next) release();
        setOccupied(next);
      };
    });
    return () => {
      stop();
      release();
    };
  }, [visible]);

  return (
    <ScrollRegion
      ref={viewport}
      label={label}
      data-slot="notice-tray"
      data-focus-inset=""
      aria-hidden={!occupied || undefined}
      tabIndex={occupied ? 0 : -1}
      styles={[styles.viewport, styles.limit(maxHeight)]}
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

/** A row that comes and goes within an `AnimatePresence` of its owner. */
function Fold({ children, onFocusExit }: Omit<RowProps, "shown">) {
  const present = useIsPresent();
  const retainFocus = useFocusExit((row) => {
    onFocusExit?.();
    handoffFocus(row, row.closest<HTMLElement>('[data-slot="notice-tray"]'));
  });

  return (
    <motion.div
      inert={!present}
      aria-hidden={!present || undefined}
      initial={{ gridTemplateRows: "0fr" }}
      animate={{ gridTemplateRows: "1fr" }}
      exit={{ gridTemplateRows: "0fr" }}
      transition={themeTransition.med}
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

interface MessageProps {
  status?: "warning" | "danger" | "pending";
  icon?: IconGlyph;
  action?: NoticeCommand;
  /** Closes the notice, whatever becomes of its cause. */
  dismiss?: NoticeCommand;
  children: ReactNode;
}

function Action({
  label,
  mark,
  message,
  ...props
}: NoticeCommand & { mark?: IconGlyph; message: string }) {
  const ref = useNoticeActionFocus();
  return (
    <Button
      ref={ref}
      size="sm"
      variant="ghost"
      {...props}
      isIconOnly={!!mark}
      aria-label={mark ? label : undefined}
      aria-describedby={message}
    >
      {mark ? <Icon glyph={mark} size="sm" /> : label}
    </Button>
  );
}

function Message({
  status,
  icon = Alert,
  action,
  dismiss,
  children,
}: MessageProps) {
  const id = useId();
  return (
    <div data-slot="tray-notice" {...stylex.props(styles.notice)}>
      <span id={id} role="status" {...stylex.props(styles.state, type.uiSm)}>
        {status === "pending" ? (
          <Spinner size="sm" />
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
      {(action || dismiss) && (
        <div {...stylex.props(styles.actions)}>
          {action && <Action {...action} message={id} />}
          {dismiss && <Action {...dismiss} mark={X} message={id} />}
        </div>
      )}
    </div>
  );
}

export interface NoticeTrayItemProps extends MessageProps {
  shown?: boolean;
  onFocusExit?(): void;
}

function Item({ shown = true, onFocusExit, ...props }: NoticeTrayItemProps) {
  return (
    <Row shown={shown} onFocusExit={onFocusExit}>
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

export const NoticeTray = Object.assign(Tray, { Row, Fold, Item, List });
