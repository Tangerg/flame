import * as stylex from "@stylexjs/stylex";
import { AnimatePresence, motion } from "motion/react";
import {
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { availableFocusTarget, useFocusExit } from "../focus";
import { NavRow, type NavRowProps } from "../basic/nav-row";
import { selectionDurationMs, useMotionDisabled } from "../selection-motion";
import { color, surface } from "../tokens.stylex";
import { vocab } from "../vocabulary";

const MENU_OPEN =
  ":has([data-popup-open], [aria-haspopup][aria-expanded=true])";

const styles = stylex.create({
  item: {
    minWidth: 0,
    userSelect: "none",
    "--row-ink": { default: null, [MENU_OPEN]: color.foreground },
    "--row-fill": { default: null, [MENU_OPEN]: surface.navHover },
  },
});

const ROW = '[data-slot="nav-row"]';
function findRow(scope: HTMLElement, id: string) {
  const rows = scope.querySelectorAll<HTMLButtonElement>(
    `[data-nav-id="${CSS.escape(id)}"] ${ROW}`,
  );
  return [...rows].find(availableFocusTarget);
}

function followItem(item: HTMLDivElement | null) {
  if (!item) return;
  const page = item.ownerDocument;
  const scope =
    item.closest<HTMLElement>('[data-slot="hover-track"]') ??
    item.parentElement;
  return () => {
    const id = item.dataset.navId;
    if (
      !id ||
      !scope ||
      (!item.contains(page.activeElement) &&
        !item.matches(MENU_OPEN) &&
        !item.hasAttribute("data-engaged"))
    ) {
      return;
    }
    const neighbor = item.nextElementSibling ?? item.previousElementSibling;
    requestAnimationFrame(() => {
      if (
        item.isConnected ||
        !scope.isConnected ||
        page.activeElement !== page.body
      ) {
        return;
      }
      const next =
        findRow(scope, id) ?? neighbor?.querySelector<HTMLButtonElement>(ROW);
      if (availableFocusTarget(next)) next.focus();
    });
  };
}

export interface NavListProps<Item extends { id: string }> {
  items: readonly Item[];
  currentId?: string;
  initial: number;
  moreLabel: string;
  lessLabel: string;
  indent?: NavRowProps["indent"];
  children(item: Item): ReactNode;
}

export function NavList<Item extends { id: string }>({
  items,
  currentId,
  initial,
  moreLabel,
  lessLabel,
  indent,
  children,
}: NavListProps<Item>) {
  const id = useId();
  const list = useRef<HTMLDivElement>(null);
  const reveal = useRef<string[]>([]);
  const [expanded, setExpanded] = useState(false);
  const [engaged, setEngaged] = useState<string>();
  const still = useMotionDisabled();
  const duration = still ? 0 : selectionDurationMs("med") / 1000;
  const extras = items.slice(initial).filter((item) => item.id !== currentId);
  const shown = expanded
    ? items
    : items.filter(
        (item, i) =>
          i < initial || item.id === currentId || item.id === engaged,
      );
  const order = JSON.stringify(shown.map((item) => item.id));
  useLayoutEffect(() => {
    if (!list.current) return;
    for (const id of reveal.current) {
      const next = findRow(list.current, id);
      if (next) {
        next.focus();
        break;
      }
    }
    reveal.current = [];
  }, [expanded]);
  const toggleExit = useFocusExit(() => {
    const rows = list.current?.querySelectorAll<HTMLButtonElement>(ROW);
    if (rows) {
      [...rows].findLast(availableFocusTarget)?.focus({ preventScroll: true });
    }
  });
  return (
    <div {...stylex.props(vocab.column)}>
      <div id={id} ref={list} role="list" {...stylex.props(vocab.column)}>
        <AnimatePresence initial={false}>
          {shown.map((item) => (
            <motion.div
              key={item.id}
              ref={followItem}
              role="listitem"
              data-nav-id={item.id}
              data-engaged={item.id === engaged ? "" : undefined}
              layout={still ? false : "position"}
              layoutDependency={order}
              initial={{ opacity: 0 }}
              animate={{ opacity: 1 }}
              transition={{ duration, ease: "easeOut" }}
              onFocusCapture={() => setEngaged(item.id)}
              onBlurCapture={() => setEngaged(undefined)}
              {...stylex.props(styles.item)}
            >
              {children(item)}
            </motion.div>
          ))}
        </AnimatePresence>
      </div>
      {extras.length > 0 && (
        <NavRow
          ref={toggleExit}
          tone="faint"
          indent={indent}
          aria-controls={id}
          expanded={expanded}
          onClick={() => {
            if (!expanded) reveal.current = extras.map((item) => item.id);
            setExpanded(!expanded);
          }}
        >
          {expanded ? lessLabel : moreLabel}
        </NavRow>
      )}
    </div>
  );
}
