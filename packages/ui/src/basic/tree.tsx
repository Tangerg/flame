import * as stylex from "@stylexjs/stylex";
import {
  createContext,
  use,
  useImperativeHandle,
  useLayoutEffect,
  useRef,
  useState,
  type ComponentPropsWithRef,
  type CSSProperties,
  type KeyboardEvent,
  type ReactElement,
  type ReactNode,
  type RefObject,
} from "react";
import {
  Button as ChevronButton,
  Collection,
  I18nProvider,
  ListLayout,
  Tree as AriaTree,
  TreeItem,
  TreeItemContent,
  TreeLoadMoreItem,
  Virtualizer,
} from "react-aria-components";
import { useContentVisible } from "../content-visibility";
import { Disclosure } from "./disclosure";
import { isImeKey } from "../keyboard";
import {
  color,
  fontSize,
  layout,
  radius,
  space,
  surface,
} from "../tokens.stylex";

const styles = stylex.create({
  tree: {
    flex: "1 1 0",
    minHeight: 0,
    overflow: "auto",
    paddingBlock: layout.controlGap,
  },
  empty: { paddingInline: layout.controlGap },
  row: { marginInline: layout.controlGap, borderRadius: radius.row },
  current: { backgroundColor: surface.current },
  hover: { backgroundColor: surface.hover },
  line: {
    display: "grid",
    gridTemplateColumns: "var(--icon-sm) minmax(0, 1fr) auto",
    alignContent: "center",
    alignItems: "center",
    gap: space.s1_5,
    minHeight: layout.controlHeightSm,
    fontSize: fontSize.uiSm,
    color: color.foreground,
    paddingInlineStart: `min(35%, calc(${layout.compactGutter} - ${layout.controlGap} + var(--tree-depth) * ${space.s3}))`,
    paddingInlineEnd: `calc(${layout.compactGutter} - ${layout.controlGap})`,
  },
  chevron: { display: "flex", justifyContent: "center" },
  end: { display: "grid", placeItems: "center", width: "var(--icon-sm)" },
  note: {
    "--ghost-hang": 1,
    gridColumn: "2 / -1",
    paddingBlock: space.s1,
    overflowWrap: "anywhere",
  },
});

const ROWS = { estimatedRowHeight: 28 };

class RowLayout extends ListLayout<unknown> {
  // A tree that only grows taller keeps the rows it has measured.
  protected override shouldInvalidateEverything(
    context: Parameters<ListLayout<unknown>["update"]>[0],
  ): boolean {
    const { heightChanged, widthChanged } = context;
    return super.shouldInvalidateEverything(
      heightChanged && !widthChanged
        ? { ...context, sizeChanged: false }
        : context,
    );
  }
}

type State = Parameters<
  NonNullable<ComponentPropsWithRef<typeof AriaTree>["render"]>
>[1]["state"];

function isListed(state: State, id: string): boolean {
  return (
    !state.selectionManager.isDisabled(id) &&
    [...state.collection].some(
      (item) => item.type === "item" && item.key === id,
    )
  );
}

type ReturnFocus = (id: string) => boolean;
const ReturnFocusContext = createContext<RefObject<ReturnFocus | null> | null>(
  null,
);

export interface TreeProps {
  ref: RefObject<HTMLDivElement | null>;
  label: string;
  /** The language of the names the tree gives its own controls. */
  locale: string;
  /** Open rows, each below the ones it stands in. */
  expanded: readonly string[];
  onExpandedChange(ids: string[]): void;
  /** Opens the rows around one and brings it into view, once each time it changes. */
  reveal?: { id: string; within: readonly string[] };
  /** Stands in place of the rows. */
  empty?: ReactNode;
  children: ReactNode;
}

/** Rows that open to the rows below them. It draws only the ones on show. */
function TreeRoot({
  ref,
  label,
  locale,
  expanded,
  onExpandedChange,
  reveal,
  empty,
  children,
}: TreeProps) {
  const visible = useContentVisible();
  const [rows] = useState(() => new RowLayout());
  const returnFocus = useRef<ReturnFocus>(null);
  const revealed = useRef<string>(undefined);
  const awaited = useRef<string>(undefined);
  useLayoutEffect(() => {
    if (!visible || revealed.current === reveal?.id) return;
    revealed.current = reveal?.id;
    awaited.current = reveal?.id;
    const closed = reveal?.within.filter((id) => !expanded.includes(id)) ?? [];
    if (closed.length > 0) onExpandedChange([...expanded, ...closed]);
  }, [visible, reveal, expanded, onExpandedChange]);

  function bringIn(state: State) {
    const viewport = ref.current;
    const id = awaited.current;
    if (!viewport || id === undefined || !isListed(state, id)) return;
    const row = rows.getLayoutInfo(id)?.rect;
    if (!row) return;
    awaited.current = undefined;
    const { scrollTop, clientHeight } = viewport;
    if (row.y < scrollTop || row.maxY > scrollTop + clientHeight) {
      viewport.scrollTop = row.y - (clientHeight - row.height) / 2;
    }
  }

  return (
    <I18nProvider locale={locale}>
      <ReturnFocusContext value={returnFocus}>
        <Virtualizer layout={rows} layoutOptions={ROWS} shouldObserveItemSize>
          <AriaTree
            ref={ref}
            aria-label={label}
            expandedKeys={expanded}
            onExpandedChange={(ids) => {
              awaited.current = undefined;
              onExpandedChange([...ids].map(String));
            }}
            selectionMode="none"
            renderEmptyState={() =>
              empty && <div {...stylex.props(styles.empty)}>{empty}</div>
            }
            render={(props, { state }) => (
              <Viewport
                {...props}
                state={state}
                viewport={ref}
                returnFocus={returnFocus}
                onArranged={bringIn}
              />
            )}
            {...stylex.props(styles.tree)}
          >
            {children}
          </AriaTree>
        </Virtualizer>
      </ReturnFocusContext>
    </I18nProvider>
  );
}

// WebKit can move the focus to a selection kept elsewhere before React Aria takes the key.
function keepRowKeys(event: KeyboardEvent<HTMLDivElement>) {
  const row = event.target;
  if (
    event.defaultPrevented ||
    event.altKey ||
    event.ctrlKey ||
    event.metaKey ||
    event.shiftKey ||
    isImeKey(event.nativeEvent) ||
    !(row instanceof HTMLElement) ||
    !row.matches("[data-slot='tree-row']")
  ) {
    return;
  }
  if (
    event.key === "ArrowLeft" ||
    event.key === "ArrowRight" ||
    (event.key === "Enter" && !row.hasAttribute("data-has-child-items"))
  ) {
    event.preventDefault();
  }
}

function Viewport({
  viewport,
  state,
  returnFocus,
  onArranged,
  ...props
}: ComponentPropsWithRef<"div"> & {
  viewport: RefObject<HTMLDivElement | null>;
  state: State;
  returnFocus: RefObject<ReturnFocus | null>;
  onArranged(state: State): void;
}) {
  useLayoutEffect(() => onArranged(state));
  const visible = useContentVisible();
  const [returningTo, setReturningTo] = useState<string | null>(null);
  const isParking = useRef(false);
  const { selectionManager } = state;
  useImperativeHandle(
    returnFocus,
    () => (id) => {
      const port = viewport.current;
      if (!visible || !port) return false;
      isParking.current = true;
      port.focus({ preventScroll: true });
      isParking.current = false;
      if (port.ownerDocument.activeElement !== port) return false;
      // React Aria can still render the previous collection in the return commit.
      setReturningTo(id);
      return true;
    },
    [viewport, visible],
  );
  useLayoutEffect(() => {
    if (returningTo === null) return;
    const port = viewport.current;
    if (!visible || !port || port.ownerDocument.activeElement !== port) {
      setReturningTo(null);
      return;
    }
    if (isListed(state, returningTo)) {
      if (!selectionManager.isFocused) selectionManager.setFocused(true);
      selectionManager.setFocusedKey(returningTo);
    }
  }, [returningTo, selectionManager, state, viewport, visible]);

  return (
    <div
      {...props}
      onKeyDownCapture={keepRowKeys}
      onFocusCapture={(event) => {
        props.onFocusCapture?.(event);
        const { currentTarget: port, target } = event;
        if (target === port && isParking.current) {
          selectionManager.setFocusedKey(null);
          selectionManager.setFocused(true);
        }
        if (returningTo === null || target === port || !port.contains(target)) {
          return;
        }
        setReturningTo(null);
        if (
          !(target instanceof HTMLElement) ||
          target.dataset.key !== returningTo
        ) {
          return;
        }
        const bounds = target.getBoundingClientRect();
        const top = port.getBoundingClientRect().top + port.clientTop;
        const bottom = top + port.clientHeight;
        if (bounds.top < top) {
          port.scrollTop += bounds.top - top;
        } else if (bounds.bottom > bottom) {
          port.scrollTop += bounds.bottom - bottom;
        }
      }}
      onBlurCapture={(event) => {
        props.onBlurCapture?.(event);
        if (!event.currentTarget.contains(event.relatedTarget)) {
          setReturningTo(null);
        }
      }}
    />
  );
}

export interface TreeRowsProps<Item extends object> {
  items: readonly Item[];
  /** What the rows show besides their items. A change draws them again. */
  dependencies?: readonly unknown[];
  children(item: Item): ReactElement;
}

/** The rows of one level. */
function TreeRows<Item extends object>(props: TreeRowsProps<Item>) {
  return <Collection {...props} />;
}

function depth(level: number) {
  return { "--tree-depth": Math.max(0, level - 1) } as CSSProperties;
}

export interface TreeRowProps {
  ref?: RefObject<HTMLDivElement | null>;
  id: string;
  /** Its name, which typing also finds it by. */
  text: string;
  "aria-describedby"?: string;
  icon?: ReactNode;
  children: ReactNode;
  end?: ReactNode;
  /** What stands below the row once it is open. An arrow then takes the icon's place. */
  rows?: ReactNode;
  isCurrent?: boolean;
  isBusy?: boolean;
  /**
   * `returnFocus` works after the row has left the screen. It answers whether the
   * tree has taken the focus, even while it waits for the row.
   */
  onOpen?(row: HTMLElement, returnFocus: () => boolean): void;
  /** Puts something around the row, such as a tooltip. */
  render?(row: ReactElement): ReactElement;
}

function TreeRow({
  ref,
  id,
  text,
  "aria-describedby": description,
  icon,
  children,
  end,
  rows,
  isCurrent,
  isBusy,
  onOpen,
  render,
  ...props
}: TreeRowProps) {
  const own = useRef<HTMLDivElement>(null);
  const row = ref ?? own;
  const returnFocus = use(ReturnFocusContext);
  return (
    <TreeItem
      {...props}
      ref={row}
      id={id}
      textValue={text}
      aria-label={text}
      data-focus-inset=""
      hasChildItems={!!rows}
      className={({ isHovered }) =>
        stylex.props(
          styles.row,
          isCurrent ? styles.current : isHovered && styles.hover,
        ).className ?? ""
      }
      render={(item) => {
        const line = (
          <div
            {...item}
            data-slot="tree-row"
            aria-describedby={description}
            aria-current={isCurrent || undefined}
          />
        );
        return render ? render(line) : line;
      }}
      onAction={
        onOpen &&
        (() => {
          if (row.current) {
            onOpen(row.current, () => returnFocus?.current?.(id) ?? false);
          }
        })
      }
    >
      <TreeItemContent>
        {({ isExpanded, level }) => (
          <div
            aria-busy={isBusy || undefined}
            {...stylex.props(styles.line)}
            style={depth(level)}
          >
            {rows ? (
              <ChevronButton slot="chevron" {...stylex.props(styles.chevron)}>
                <Disclosure.Indicator expanded={isExpanded} leading />
              </ChevronButton>
            ) : (
              icon
            )}
            {children}
            {end && <span {...stylex.props(styles.end)}>{end}</span>}
          </div>
        )}
      </TreeItemContent>
      {rows}
    </TreeItem>
  );
}

function Line({ level, children }: { level: number; children: ReactNode }) {
  return (
    <div {...stylex.props(styles.row, styles.line)} style={depth(level)}>
      <div {...stylex.props(styles.note)}>{children}</div>
    </div>
  );
}

export interface TreeNoteProps {
  id: string;
  text: string;
  /** It holds a control, which the arrow keys reach like a row. */
  isAction?: boolean;
  children: ReactNode;
}

/** What a level of the tree says or offers besides its rows. */
function TreeNote({ id, text, isAction, children }: TreeNoteProps) {
  return (
    <TreeItem
      id={id}
      textValue={text}
      isDisabled={!isAction}
      focusMode={isAction ? "child" : undefined}
    >
      <TreeItemContent>
        {({ level }) => <Line level={level}>{children}</Line>}
      </TreeItemContent>
    </TreeItem>
  );
}

export interface TreeLoaderProps {
  isLoading: boolean;
  /** Reads on once the end of the level comes near. */
  onLoadMore?(): void;
  children: ReactNode;
}

/** Stands at the end of a level that is still read. */
function TreeLoader({ children, ...props }: TreeLoaderProps) {
  return (
    <TreeLoadMoreItem {...props}>
      {({ level }) => <Line level={level}>{children}</Line>}
    </TreeLoadMoreItem>
  );
}

export const Tree = Object.assign(TreeRoot, {
  Rows: TreeRows,
  Row: TreeRow,
  Note: TreeNote,
  Loader: TreeLoader,
});
