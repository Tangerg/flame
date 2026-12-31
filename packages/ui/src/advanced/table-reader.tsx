import { Maximize } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import {
  useCallback,
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type ComponentType,
  type ReactNode,
  type RefObject,
} from "react";
import { Button } from "../basic/button";
import { useContentVisible } from "../content-visibility";
import { CopyButton } from "../basic/copy-button";
import { Icon } from "../basic/font-scale";
import { LightboxDialog } from "./lightbox-dialog";
import { lightbox } from "./lightbox-dialog.stylex";
import { Prose } from "../basic/prose";
import { ProseTable } from "../basic/prose-table";
import { reading } from "./reading.stylex";
import { ScrollFrame } from "../basic/scroll-frame";
import { hasScrollRange, useScrollReach } from "../scroll-reach";
import {
  handleTableKeyDown,
  headerActionInset,
  numericColumnWidth,
  restoreTablePosition,
  tablePosition,
  trackTableRoom,
  trackTableScroll,
  type RowRange,
  type TablePosition,
} from "./table-viewport";
import { color, fontSize, motion, prose, room, space } from "../tokens.stylex";
import { Tooltip } from "../basic/tooltip";

// Rewrapping the last column when a table starts to scroll could keep it scrolling even after
// every row would fit again, so its rail takes the room that a cell leaves at its end.
const CELL_INSET = "calc(var(--fs-ui-md) / 2)";

const styles = stylex.create({
  frame: {
    display: "grid",
    gridTemplateColumns: "minmax(0, 1fr)",
    gridTemplateRows: {
      default: "minmax(0, 1fr)",
      ":is([data-clipped])": "auto minmax(0, 1fr)",
    },
    alignItems: "start",
    "--table-gap": { default: space.s1, ":is([data-prose] *)": prose.step },
    rowGap: "var(--table-gap)",
    width: {
      default: "calc(100% + 2 * var(--table-bleed, 0px))",
      // It keeps its start in line with the text and grows at its end.
      ":is([data-wide])": `max(100% + 2 * var(--table-bleed, 0px), (100% + ${reading.width}) / 2 - ${room.wideMargin})`,
    },
    minWidth: 0,
    minHeight: "var(--table-min-height, 0px)",
    maxHeight: "min(36rem, 80dvh)",
    containerName: "table-reader",
    containerType: "inline-size",
  },
  actions: {
    display: "flex",
    justifySelf: "end",
    gap: space.s0_5,
    userSelect: "none",
    transitionProperty: "opacity",
    transitionDuration: motion.fast,
    transitionTimingFunction: motion.easeOut,
    marginBlockStart: {
      ":is([data-table-actions] > *)": "var(--table-actions-offset)",
    },
    marginInlineEnd: {
      ":is([data-table-actions] > *)": "var(--table-action-inset)",
    },
    // Without room in the heading they hang in the gap above the table.
    translate: {
      ":is(:not([data-clipped], [data-table-actions]) > *)":
        "0 var(--table-actions-lift, calc(-100% + var(--spacing)))",
    },
    zIndex: 2,
  },
  clipped: {
    justifySelf: "stretch",
    justifyContent: "flex-end",
    alignItems: "center",
    flexWrap: "wrap",
  },
  reveal: {
    "@media (hover: hover)": {
      ':not([data-slot="table-reader"]:is(:hover, :focus-within) > [data-on-approach], [data-prose-level]:hover + [data-slot="table-reader"] > [data-on-approach])':
        {
          opacity: 0,
          pointerEvents: "none",
        },
    },
  },
  count: {
    marginInlineStart: "var(--table-bleed, 0px)",
    marginInlineEnd: "auto",
    color: color.muted,
    fontSize: fontSize.uiSm,
    fontVariantNumeric: "tabular-nums",
  },
  viewport: {
    containerType: "inline-size",
    "--table-column-limit": "clamp(12em, 100cqi - 18em, 40ch)",
    alignSelf: "stretch",
    minWidth: 0,
    minHeight: 0,
    maxWidth: "100%",
    maxHeight: "min(32rem, 66dvh)",
    clipPath: "inset(0)",
    overscrollBehaviorX: {
      default: "auto",
      ":is([data-column-range])": "contain",
    },
  },
  preview: {
    "--table-edge": lightbox.documentInset,
    width: "max-content",
    minWidth: "100%",
  },
});

interface ColumnFit {
  /** The first column names the rows and leaves room for the others beside it. */
  pinned: boolean;
  /** A whole number of the others takes up that room. */
  whole: boolean;
}

const FREE: ColumnFit = { pinned: false, whole: false };

function useColumnFit(
  tableRef: RefObject<HTMLTableElement | null>,
  children: ReactNode,
  enabled = true,
): ColumnFit {
  const [fit, setFit] = useState(FREE);
  useLayoutEffect(() => {
    const settle = ({ pinned, whole }: ColumnFit) =>
      setFit((prev) =>
        prev.pinned === pinned && prev.whole === whole
          ? prev
          : { pinned, whole },
      );
    const table = tableRef.current;
    const frame = table?.parentElement;
    const port = frame?.closest<HTMLElement>('[role="region"]');
    const columns = Array.from(table?.tHead?.rows[0]?.cells ?? []);
    const first = columns[0];
    if (
      !enabled ||
      !table ||
      !frame ||
      !port ||
      !first ||
      columns.length < 3 ||
      // Don't leave links or a whole column behind the row labels.
      table.querySelector("a, button, input, [tabindex]")
    ) {
      settle(FREE);
      return;
    }
    // Use sizes from before distributing spare space. Reusing the widened
    // values would keep a scrollbar after the table fits again.
    const natural = table.offsetWidth;
    const values = columns.slice(1);
    const unit = hasScrollRange(natural, port.clientWidth)
      ? numericColumnWidth(values)
      : 0;
    const release = () => frame.style.removeProperty("--table-value-width");
    const measure = () => {
      const width = port.clientWidth;
      const label = first.offsetWidth;
      const available = width - label;
      const fits =
        hasScrollRange(unit ? natural : table.offsetWidth, width) &&
        label > 0 &&
        label <= Math.round(width / 3) &&
        (unit
          ? unit <= available
          : columns.every((cell) => cell.offsetWidth <= available));
      if (!fits) {
        release();
        settle(FREE);
        return;
      }
      if (unit) {
        // Preserve fractional space. Rounding both widths independently
        // can make WebKit snap the first column a pixel past the edge.
        const exactWidth =
          parseFloat(getComputedStyle(port).width) -
          parseFloat(getComputedStyle(first).width);
        const step = exactWidth / Math.floor(available / unit);
        frame.style.setProperty("--table-value-width", step + "px");
      }
      // A mixed-width table must be free to reveal any part of a cell.
      const step = width / Math.round(width / label);
      const whole =
        unit > 0 ||
        columns.every((cell) => Math.abs(cell.offsetWidth - step) < 1);
      settle({ pinned: true, whole });
    };
    measure();
    const resize = new ResizeObserver(measure);
    resize.observe(port);
    for (const cell of columns) resize.observe(cell);
    return () => {
      resize.disconnect();
      release();
    };
  }, [enabled, tableRef, children]);
  return fit;
}

function TablePreview({
  tableRef,
  children,
}: {
  tableRef: RefObject<HTMLTableElement | null>;
  children: ReactNode;
}) {
  const { pinned } = useColumnFit(tableRef, children);
  return (
    <Prose
      scale="message"
      data-slot="table-reader-preview"
      {...stylex.props(styles.preview)}
    >
      <ProseTable ref={tableRef} pinnedHeader pinnedColumn={pinned}>
        {children}
      </ProseTable>
    </Prose>
  );
}

const isSameRange = (from: RowRange | null, to: RowRange | null) =>
  from?.count === to?.count && from?.range === to?.range;

export interface TableReaderProps {
  children: ReactNode;
  labels: {
    content: string;
    expand: string;
    viewFull: string;
    preview: string;
    close: string;
    rows(count: number): string;
  };
  copy: {
    material: string | (() => string);
    label: string;
    copiedLabel: string;
    write?: (value: {
      plainText: string;
      htmlText?: string;
    }) => Promise<boolean>;
  };
  /** Goes around the table in the dialog, for links that leave it. */
  Preview?: ComponentType<TableReaderPreviewProps>;
}

export interface TableReaderPreviewProps {
  children: ReactNode;
  navigation: {
    origin: RefObject<HTMLButtonElement | null>;
    onOpen(): void;
  };
}

export function TableReader({
  children,
  labels,
  copy,
  Preview,
}: TableReaderProps) {
  const visible = useContentVisible();
  const tableRef = useRef<HTMLTableElement>(null);
  const [direction, setDirection] = useState<"ltr" | "rtl">("ltr");
  // The table resolves the header's first strong character. Both viewports
  // must start at that edge even in a message written the other way.
  useLayoutEffect(() => {
    setDirection(tableRef.current?.matches(":dir(rtl)") ? "rtl" : "ltr");
  }, [children]);
  const { write } = copy;
  const [shown, setShown] = useState<RowRange | null>(null);
  const track = useCallback(
    (node: HTMLElement) => {
      const width = trackTableRoom(node);
      const rows = trackTableScroll(
        node,
        (next) => {
          setShown((prev) => (isSameRange(prev, next) ? prev : next));
        },
        direction === "rtl" ? -1 : 1,
      );
      return {
        measure() {
          width.measure();
          rows.measure();
        },
        disconnect() {
          width.disconnect();
          rows.disconnect();
        },
      };
    },
    [direction],
  );
  const {
    props: scroll,
    horizontal,
    vertical,
  } = useScrollReach(visible ? track : undefined, "content");
  const reachable = scroll.tabIndex === 0;
  const fit = useColumnFit(tableRef, children, visible && horizontal);
  const rows = vertical ? shown : null;
  const rowCountId = useId();
  const expandLabel = reachable ? labels.viewFull : labels.expand;
  const [preview, setPreview] = useState<"closed" | "open" | "navigated">(
    "closed",
  );
  const previewOpen = preview === "open";
  const expandRef = useRef<HTMLButtonElement>(null);
  const previewTableRef = useRef<HTMLTableElement>(null);
  const pendingPreview = useRef<TablePosition | null>(null);
  const frameRef = useRef<HTMLDivElement>(null);
  const actionsRef = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const root = frameRef.current;
    const actions = actionsRef.current;
    const table = tableRef.current;
    if (!visible || !root || !actions || !table) return;
    const measure = () => {
      const head = table.querySelector(":scope > thead");
      const cell = table.querySelector(":scope > tbody > tr > :is(td, th)");
      const toolbar = actions.getBoundingClientRect();
      const header = head?.getBoundingClientRect();
      const style = getComputedStyle(root);
      // Overlay only empty space in the last heading. Moving the buttons
      // must not change the width of any column.
      const inset =
        !reachable && header && header.height >= toolbar.height
          ? headerActionInset(table, style.direction, toolbar.width)
          : undefined;
      root.toggleAttribute("data-table-actions", inset !== undefined);
      if (inset !== undefined && header) {
        root.style.setProperty("--table-action-inset", `${inset}px`);
        root.style.setProperty(
          "--table-actions-offset",
          `${(header.height - toolbar.height) / 2}px`,
        );
      }
      // Keep one body line visible below the sticky header in a short reading viewport.
      let height =
        (header?.height ?? 0) +
        (reachable ? toolbar.height + parseFloat(style.rowGap) : 0);
      if (cell) {
        const line = getComputedStyle(cell);
        height +=
          parseFloat(line.lineHeight) +
          parseFloat(line.paddingBlockStart) +
          parseFloat(line.paddingBlockEnd);
      }
      root.style.setProperty("--table-min-height", `${height}px`);
    };
    measure();
    // Moving the toolbar changes the observed frame height.
    let frame: number | undefined;
    const resize = new ResizeObserver(() => {
      if (frame !== undefined) return;
      frame = requestAnimationFrame(() => {
        frame = undefined;
        measure();
      });
    });
    resize.observe(root);
    resize.observe(actions);
    // The table resizes with its header and rows, so streamed cells are measured after
    // layout instead of on every render.
    resize.observe(table);
    const end = table.tHead?.rows.item(0)?.lastElementChild;
    if (end) resize.observe(end);
    return () => {
      resize.disconnect();
      if (frame !== undefined) cancelAnimationFrame(frame);
      delete root.dataset.tableActions;
      root.style.removeProperty("--table-min-height");
      root.style.removeProperty("--table-action-inset");
      root.style.removeProperty("--table-actions-offset");
    };
  }, [visible, reachable]);

  function handlePreviewOpenChange(open: boolean) {
    pendingPreview.current = open ? tablePosition(tableRef.current) : null;
    setPreview(open ? "open" : "closed");
  }

  function preparePreview(viewport: HTMLDivElement | null) {
    const opening = pendingPreview.current;
    pendingPreview.current = null;
    if (!opening || !viewport) return;

    restoreTablePosition(viewport, previewTableRef.current, opening);
  }

  const previewContent = (
    <TablePreview tableRef={previewTableRef}>{children}</TablePreview>
  );

  return (
    <div
      ref={frameRef}
      data-slot="table-reader"
      data-reading-focus="passage"
      data-clipped={reachable ? "" : undefined}
      tabIndex={-1}
      {...stylex.props(styles.frame)}
    >
      <div
        ref={actionsRef}
        data-slot="table-reader-actions"
        data-on-approach=""
        {...stylex.props(
          styles.actions,
          reachable ? styles.clipped : styles.reveal,
        )}
      >
        {rows && (
          <span {...stylex.props(styles.count)}>
            <span id={rowCountId} className="sr-only">
              {labels.rows(rows.count)}
            </span>
            <bdi aria-hidden="true" dir="ltr">
              {rows.range} / {rows.count}
            </bdi>
          </span>
        )}
        <LightboxDialog
          open={previewOpen}
          onOpenChange={handlePreviewOpenChange}
          onKeyDown={(event) =>
            handleTableKeyDown(event, previewTableRef.current)
          }
          prepareDocument={preparePreview}
          finalFocus={preview !== "navigated"}
          title={labels.preview}
          kind="document"
          edgeToEdge
          closeLabel={labels.close}
          contentLabel={labels.content}
          contentDirection={direction}
          renderEntry={(trigger) =>
            trigger && (
              <Tooltip disabled={reachable}>
                {trigger}
                <Tooltip.Content>{expandLabel}</Tooltip.Content>
              </Tooltip>
            )
          }
          trigger={
            <Button
              ref={expandRef}
              aria-expanded={previewOpen}
              aria-haspopup="dialog"
              aria-label={expandLabel}
              variant="ghost"
              size="sm"
              isIconOnly={!reachable}
            >
              <Icon glyph={Maximize} />
              {reachable && expandLabel}
            </Button>
          }
        >
          {Preview ? (
            <Preview
              navigation={{
                origin: expandRef,
                onOpen: () => {
                  pendingPreview.current = null;
                  setPreview("navigated");
                },
              }}
            >
              {previewContent}
            </Preview>
          ) : (
            previewContent
          )}
        </LightboxDialog>
        <CopyButton
          material={copy.material}
          label={copy.label}
          copiedLabel={copy.copiedLabel}
          write={
            write &&
            ((plainText) =>
              write({ plainText, htmlText: tableRef.current?.outerHTML }))
          }
        />
      </div>
      <ScrollFrame
        {...scroll}
        dir={direction}
        pinnedHeader
        pinnedStart={fit.pinned}
        wholeColumns={fit.whole}
        reach={{ horizontal, vertical }}
        endRoom={CELL_INSET}
        contentElement={
          <ProseTable ref={tableRef} pinnedHeader pinnedColumn={fit.pinned} />
        }
        data-slot="table-reader-viewport"
        {...stylex.props(styles.viewport)}
        role={reachable ? "region" : undefined}
        aria-label={reachable ? labels.content : undefined}
        aria-describedby={rows ? rowCountId : undefined}
        data-column-range={horizontal ? "" : undefined}
        data-whole-columns={fit.whole ? "" : undefined}
        data-focus-inset={reachable ? "" : undefined}
        onKeyDown={(event) => handleTableKeyDown(event, tableRef.current)}
      >
        {children}
      </ScrollFrame>
    </div>
  );
}
