import { Maximize } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import {
  createContext,
  use,
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type ComponentType,
  type ReactNode,
  type RefObject,
} from "react";
import { Button } from "../basic/button";
import { CopyButton } from "../basic/copy-button";
import { Icon } from "../basic/font-scale";
import { LightboxDialog } from "./lightbox-dialog";
import { lightbox } from "./lightbox-dialog.stylex";
import { Prose } from "../basic/prose";
import { ProseTable } from "../basic/prose-table";
import { reading } from "./reading.stylex";
import { ScrollFrame } from "../basic/scroll-frame";
import { FREE, trackColumnFit } from "./table-columns";
import { FITS, trackTable } from "./table-room";
import {
  handleTableKeyDown,
  restoreTablePosition,
  tablePosition,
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
    maxHeight: "min(36rem, 80dvh)",
  },
  actions: {
    display: "flex",
    justifySelf: "end",
    gap: space.s0_5,
    userSelect: "none",
    transitionProperty: "opacity",
    transitionDuration: motion.fast,
    transitionTimingFunction: motion.easeOut,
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
    alignSelf: "stretch",
    minWidth: 0,
    minHeight: 0,
    maxWidth: "100%",
    maxHeight: "min(32rem, 66dvh)",
    clipPath: "inset(0)",
    overscrollBehaviorX: {
      default: "auto",
      ":is([data-scrolls-across])": "contain",
    },
  },
  preview: {
    "--table-edge": lightbox.documentInset,
    width: "max-content",
    minWidth: "100%",
  },
});

/** What the preview shows. As a child it would have its button drawn again with every row. */
const RowsContext = createContext<ReactNode>(null);

function TablePreview({
  tableRef,
}: {
  tableRef: RefObject<HTMLTableElement | null>;
}) {
  const rows = use(RowsContext);
  const [{ pinned }, setFit] = useState(FREE);
  useLayoutEffect(
    () => trackColumnFit(tableRef.current!, setFit),
    [tableRef, rows],
  );
  return (
    <Prose
      scale="message"
      data-slot="table-reader-preview"
      {...stylex.props(styles.preview)}
    >
      <ProseTable ref={tableRef} pinnedHeader pinnedColumn={pinned}>
        {rows}
      </ProseTable>
    </Prose>
  );
}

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
  const frameRef = useRef<HTMLDivElement>(null);
  const actionsRef = useRef<HTMLDivElement>(null);
  const viewportRef = useRef<HTMLDivElement>(null);
  const tableRef = useRef<HTMLTableElement>(null);
  const tracked = useRef<ReturnType<typeof trackTable>>(null);
  const [{ share, fit, rows }, setLayout] = useState(FITS);
  const [direction, setDirection] = useState<"ltr" | "rtl">("ltr");
  useLayoutEffect(() => {
    // The table resolves the header's first strong character. Both viewports
    // must start at that edge even in a message written the other way.
    setDirection(tableRef.current!.matches(":dir(rtl)") ? "rtl" : "ltr");
    tracked.current?.refresh();
  }, [children]);
  useLayoutEffect(() => {
    const table = trackTable(
      {
        frame: frameRef.current!,
        actions: actionsRef.current!,
        viewport: viewportRef.current!,
        table: tableRef.current!,
      },
      (change) => setLayout((last) => ({ ...last, ...change })),
    );
    tracked.current = table;
    return table.stop;
  }, []);
  const { write } = copy;
  const reachable = share.across < 1 || share.down < 1;
  const rowCountId = useId();
  const expandLabel = reachable ? labels.viewFull : labels.expand;
  const [preview, setPreview] = useState<"closed" | "open" | "navigated">(
    "closed",
  );
  const previewOpen = preview === "open";
  const expandRef = useRef<HTMLButtonElement>(null);
  const previewTableRef = useRef<HTMLTableElement>(null);
  const pendingPreview = useRef<TablePosition | null>(null);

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

  const previewContent = <TablePreview tableRef={previewTableRef} />;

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
        <RowsContext value={children}>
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
        </RowsContext>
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
        ref={viewportRef}
        dir={direction}
        label={labels.content}
        pinnedHeader
        pinnedStart={fit.pinned}
        wholeColumns={fit.whole}
        share={share}
        endRoom={CELL_INSET}
        contentElement={
          <ProseTable ref={tableRef} pinnedHeader pinnedColumn={fit.pinned} />
        }
        data-slot="table-reader-viewport"
        {...stylex.props(styles.viewport)}
        aria-describedby={rows ? rowCountId : undefined}
        data-whole-columns={fit.whole ? "" : undefined}
        data-focus-inset={reachable ? "" : undefined}
        onKeyDown={(event) => handleTableKeyDown(event, tableRef.current)}
      >
        {children}
      </ScrollFrame>
    </div>
  );
}
