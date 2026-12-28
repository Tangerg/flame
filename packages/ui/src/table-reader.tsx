import { Maximize } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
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
import { CopyButton } from "./copy-button";
import { Icon } from "./font-scale";
import { LightboxDialog } from "./lightbox-dialog";
import {
  scrollReaderWithForeignSelection,
  scrollReaderWithLocalArrow,
} from "./reader-selection";
import { ScrollFrame } from "./scroll-frame";
import { useScrollReach } from "./scroll-reach";
import {
  headerFitsActions,
  restoreTablePosition,
  tablePosition,
  tabToVisibleBodyAction,
  trackTableScroll,
  type RowRange,
  type TablePosition,
} from "./table-viewport";
import { color, fontSize, motion, space } from "./tokens.stylex";
import { Tooltip } from "./tooltip";

const styles = stylex.create({
  frame: {
    display: "grid",
    gridTemplateColumns: {
      default: "minmax(0, max-content)",
      ':is([data-table-actions="beside"])':
        "minmax(0, max-content) max-content",
    },
    gridTemplateRows: {
      default: "auto minmax(0, 1fr)",
      ":is([data-table-actions])": "minmax(0, 1fr)",
    },
    alignItems: "start",
    rowGap:
      "var(--table-row-gap, var(--prose-space, calc(var(--fs-prose) / 4)))",
    columnGap: space.s2,
    width: "calc(100% + 2 * var(--table-bleed, 0px))",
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
    paddingTop: "var(--table-actions-offset, calc(var(--spacing) * 0.5))",
    userSelect: "none",
    transitionProperty: "opacity",
    transitionDuration: motion.fast,
    transitionTimingFunction: motion.easeOut,
    gridColumn: { ':is([data-table-actions="beside"] > *)': "2" },
    gridRow: { ':is([data-table-actions="beside"] > *)': "1" },
    zIndex: { ':is([data-table-actions="header"] > *)': 2 },
  },
  clipped: {
    justifySelf: "stretch",
    justifyContent: "flex-end",
    alignItems: "center",
    flexWrap: "wrap",
  },
  reveal: {
    "@media (hover: hover)": {
      ':not([data-slot="table-reader"]:is(:hover, :focus-within) > *, [data-prose-level]:hover + [data-slot="table-reader"] > *)':
        {
          opacity: 0,
          pointerEvents: "none",
        },
    },
  },
  count: {
    marginInlineEnd: "auto",
    color: color.muted,
    fontSize: fontSize.uiSm,
    fontVariantNumeric: "tabular-nums",
  },
  viewport: {
    "--table-column-limit": "clamp(12em, 100cqi - 14em, 40ch)",
    alignSelf: "stretch",
    minWidth: 0,
    minHeight: 0,
    maxWidth: "100%",
    maxHeight: "min(32rem, 66dvh)",
    overflow: "auto",
    clipPath: "inset(0)",
    overscrollBehavior: "contain auto",
  },
  preview: { width: "max-content" },
});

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
  renderPreview?: (
    table: ReactNode,
    navigation: {
      origin: RefObject<HTMLButtonElement | null>;
      onOpen(): void;
    },
  ) => ReactNode;
}

export function TableReader({
  children,
  labels,
  copy,
  renderPreview,
}: TableReaderProps) {
  const visible = useContentVisible();
  const { write } = copy;
  const [shown, setShown] = useState<RowRange | null>(null);
  const track = useCallback(
    (node: HTMLElement) =>
      trackTableScroll(node, (next) => {
        setShown((prev) =>
          prev?.count === next?.count && prev?.range === next?.range
            ? prev
            : next,
        );
      }),
    [],
  );
  const { props: scroll, vertical } = useScrollReach(
    visible ? track : undefined,
  );
  const reachable = scroll.tabIndex === 0;
  const rows = vertical ? shown : null;
  const rowCountId = useId();
  const expandLabel = reachable ? labels.viewFull : labels.expand;
  const [preview, setPreview] = useState<"closed" | "open" | "navigated">(
    "closed",
  );
  const previewOpen = preview === "open";
  const expandRef = useRef<HTMLButtonElement>(null);
  const tableRef = useRef<HTMLTableElement>(null);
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
      // Measure the intrinsic table, so placing the controls never forces a horizontal scroll.
      const space = toolbar.width + parseFloat(style.columnGap);
      const compact = !reachable && header && header.height >= toolbar.height;
      if (compact && header.width + space <= root.getBoundingClientRect().width)
        root.dataset.tableActions = "beside";
      else if (compact && headerFitsActions(table, style.direction, space))
        root.dataset.tableActions = "header";
      else delete root.dataset.tableActions;
      // Keep one body line visible below the sticky header in a short reading viewport.
      let height =
        (header?.height ?? 0) +
        (root.dataset.tableActions
          ? 0
          : toolbar.height + parseFloat(style.rowGap));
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
    return () => {
      resize.disconnect();
      if (frame !== undefined) cancelAnimationFrame(frame);
      delete root.dataset.tableActions;
      root.style.removeProperty("--table-min-height");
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
    <div
      data-prose=""
      data-slot="table-reader-preview"
      {...stylex.props(styles.preview)}
    >
      <table ref={previewTableRef} dir="auto" data-slot="prose-table">
        {children}
      </table>
    </div>
  );

  return (
    <div
      ref={frameRef}
      data-slot="table-reader"
      data-clipped={reachable ? "" : undefined}
      tabIndex={-1}
      {...stylex.props(styles.frame)}
    >
      <div
        ref={actionsRef}
        data-slot="table-reader-actions"
        data-markdown-copy="exclude"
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
            tabToVisibleBodyAction(event, previewTableRef.current)
          }
          prepareDocument={preparePreview}
          finalFocus={preview !== "navigated"}
          title={labels.preview}
          kind="document"
          closeLabel={labels.close}
          contentLabel={labels.content}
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
          {renderPreview
            ? renderPreview(previewContent, {
                origin: expandRef,
                onOpen: () => {
                  pendingPreview.current = null;
                  setPreview("navigated");
                },
              })
            : previewContent}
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
        pinnedHeader
        contentElement={
          <table ref={tableRef} dir="auto" data-slot="prose-table" />
        }
        data-slot="table-reader-viewport"
        {...stylex.props(styles.viewport)}
        role={reachable ? "region" : undefined}
        aria-label={reachable ? labels.content : undefined}
        aria-describedby={rows ? rowCountId : undefined}
        data-focus-inset={reachable ? "" : undefined}
        onKeyDown={(event) => {
          tabToVisibleBodyAction(event, tableRef.current);
          scrollReaderWithForeignSelection(event, "both", "nearest");
          scrollReaderWithLocalArrow(event);
        }}
      >
        {children}
      </ScrollFrame>
    </div>
  );
}
