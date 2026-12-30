import * as stylex from "@stylexjs/stylex";
import {
  Component,
  createContext,
  useContext,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type ComponentPropsWithRef,
  type ReactNode,
  type Ref,
  type RefObject,
} from "react";
import { createPortal } from "react-dom";
import { useContentVisible } from "./content-visibility";
import { CARD_SURFACE } from "./control-surface";
import { bequeathFocus } from "./focus";
import { HeadingLevel, useHeadingTag } from "./heading-level";
import { NoticeFocus } from "./notice";
import { SearchField, type SearchFieldProps } from "./search-field";
import { useSharedRef } from "./shared-ref";
import { SurfaceContext } from "./surface-context";
import { BODY, useViewPlace, ViewsContext } from "./view-places";
import { clsx } from "clsx";
import {
  color,
  font,
  layout,
  leading,
  radius,
  rowInset,
  space,
  surface,
  type,
  weight,
} from "./tokens.stylex";

const styles = stylex.create({
  panel: {
    width: "100%",
    containerType: "inline-size",
    maxWidth: layout.pageWidth,
    marginInline: "auto",
    minHeight: "100%",
    flexShrink: 0,
    color: color.foreground,
    backgroundColor: surface.canvas,
    backgroundImage: {
      default: null,
      ":is([data-paper-texture] *)": surface.texture,
    },
    fontFamily: font.sans,
    lineHeight: leading.body,
    minWidth: 0,
    overflowWrap: "anywhere",
  },
  standIn: {
    width: "100%",
    maxWidth: layout.pageWidth,
    marginInline: "auto",
    containerType: "inline-size",
  },
  content: {
    display: "flex",
    flexDirection: "column",
    gap: layout.sectionGap,
    width: "100%",
    minWidth: 0,
    paddingInline: {
      default: layout.pageGutter,
      "@container (max-width: 600px)": layout.compactGutter,
    },
    "--panel-block": layout.pageBlock,
    paddingBlock: "var(--panel-block)",
  },
  compactContent: {
    gap: layout.contentGap,
    paddingInline: layout.compactGutter,
    "--panel-block": layout.compactGutter,
  },
  viewportPanel: {
    display: "flex",
    flexDirection: "column",
    flexGrow: 1,
    flexShrink: 1,
    flexBasis: 0,
    minHeight: 0,
  },
  viewportContent: {
    flex: 1,
    minHeight: 0,
    gap: layout.controlGap,
    paddingBlockEnd: 0,
  },
  edgePanel: { maxWidth: "none" },
  edgeContent: {
    flex: 1,
    minHeight: 0,
    gap: 0,
    paddingInline: 0,
    "--panel-block": 0,
  },
  edgeHeader: { paddingInline: layout.edgeGutter },
  edgeControls: {
    gap: layout.controlGap,
    paddingInline: layout.edgeGutter,
    paddingBlock: space.s1_5,
    // The glyph of a closing icon button ends on the text edge, not its fill.
    "--toolbar-end": "calc((1rem - var(--control-height-sm)) / 2)",
  },
  edgeBody: { flex: 1, minHeight: 0, gap: 0 },
  center: {
    display: "grid",
    flex: 1,
    alignContent: "safe center",
    minWidth: 0,
    minHeight: 0,
    overflowY: "auto",
  },
  // The scroller reaches the edges and keeps the page's measure inside. Where the
  // page fills the pane, its text starts in line with the controls.
  edgePage: {
    marginInline: 0,
    marginBlockStart: 0,
    paddingInline: `max(${layout.edgeGutter}, calc((100% - ${layout.pageWidth}) / 2 + ${layout.pageGutter}))`,
    paddingBlockStart: layout.contentGap,
    paddingBlockEnd: layout.pageBlock,
    borderRadius: 0,
  },
  header: {
    display: "grid",
    gap: layout.controlGap,
    minWidth: 0,
  },
  controls: {
    display: "flex",
    flexDirection: "column",
    gap: layout.contentGap,
    paddingBlock: layout.controlGap,
    backgroundColor: surface.canvas,
    backgroundImage: {
      default: null,
      ":is([data-paper-texture] *)": surface.texture,
    },
    minWidth: 0,
  },
  compactControls: { paddingBlock: 0 },
  body: {
    display: "flex",
    flexDirection: "column",
    gap: layout.sectionGap,
    minWidth: 0,
  },
  bodyViewport: {
    flex: 1,
    minHeight: 0,
    overflowY: "auto",
    overscrollBehaviorY: "contain",
    // The scroller reaches out so that bleeding fills (list rows, hanging fields)
    // at the text edge, and rings on the first and last line, are not clipped.
    marginInline: `calc(-1 * ${space.s3})`,
    paddingInline: space.s3,
    marginBlockStart: `calc(-1 * ${space.s1})`,
    paddingBlockStart: space.s1,
    // Its last line runs out under the panel's edge and rests above it.
    paddingBlockEnd: "var(--panel-block)",
    borderRadius: radius.row,
    // A ring around the whole page would outshout what is on it.
    outline: {
      default: null,
      ":focus-visible": {
        default: "none",
        "@media (forced-colors: active)": "var(--focus-ring)",
      },
    },
    backgroundImage: {
      default: null,
      ":focus-visible": `linear-gradient(${surface.controlEdge} 0 0)`,
    },
    backgroundRepeat: "no-repeat",
    backgroundSize: "2px var(--control-height-sm)",
    backgroundPosition: {
      default: `left 0 top ${space.s2}`,
      ":dir(rtl)": `right 0 top ${space.s2}`,
    },
  },
  feedback: {
    // Without a notice it takes no room.
    display: {
      default: "contents",
      ":has(> [data-slot='notice'])": "grid",
    },
    minWidth: 0,
    minHeight: 0,
    maxHeight: "min(40%, 16rem)",
    overflowY: "auto",
    overscrollBehaviorY: "contain",
    marginInline: `calc(-1 * ${space.s2})`,
    paddingInline: space.s2,
    gap: space.s2,
    paddingBlock: space.s1,
  },
  edgeFeedback: { marginInline: 0, paddingInline: layout.edgeGutter },
  actions: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    gap: layout.controlGap,
    minWidth: 0,
    "--ghost-hang": 0,
  },
  description: {
    margin: 0,
    color: color.muted,
    maxWidth: "60ch",
    textWrap: "pretty",
  },
  toolbar: {
    // A toolbar starts its row: a leading borderless button keeps the text edge.
    "--ghost-hang": 1,
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    gap: layout.controlGap,
    minWidth: 0,
  },
  toolbarWithActions: { alignItems: "start" },
  // Wraps its own controls beside the actions, which move below it only when its
  // widest control no longer fits next to them. Growing, not an auto margin, puts the
  // actions on the trailing edge, so once below they start on the leading one.
  toolbarLead: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    gap: layout.controlGap,
    flex: "1 1 0",
    minWidth: "min-content",
    minHeight: "max(var(--control-height-md), var(--control-target-min))",
  },
  toolbarActions: {
    minHeight: "max(var(--control-height-md), var(--control-target-min))",
    marginInlineEnd: "var(--toolbar-end, 0px)",
  },
  title: {
    margin: 0,
    fontWeight: weight.semibold,
    color: color.foreground,
    flexGrow: 1,
    minWidth: 0,
    overflowWrap: "anywhere",
    textWrap: "balance",
    // Focused by code to say where reading continues. It does nothing, so it draws no ring.
    outline: { default: null, ':is([tabindex="-1"])': "none" },
  },
  row: {
    display: "grid",
    gridTemplateColumns: "minmax(0,1fr)",
    alignContent: "start",
    gap: layout.contentGap,
    borderRadius: radius.row,
    paddingInline: rowInset.inline,
    paddingBlock: layout.rowPadding,
    minWidth: 0,
    overflowWrap: "anywhere",
  },
  // The whole bar hangs by the row bleed: whichever control starts a line,
  // after any wrap, puts its fill on the panel fill line and its glyph or text
  // on the column edge (see RecordGroup).
  filters: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "flex-start",
    gap: layout.controlGap,
    minWidth: 0,
    marginInlineStart: `calc(-1 * ${space.s3})`,
  },
  // Sized by its search and actions, so the filters wrap to the next line before
  // the actions break away from the search, keeping reading and focus order.
  filterLead: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    gap: layout.controlGap,
    flex: "1 1 auto",
    minWidth: 0,
  },
  filterSearch: { flex: "1 1 12rem", width: "12rem", minWidth: 0 },
  hang: {
    display: "flex",
    minWidth: 0,
    marginInlineStart: `calc(-1 * ${space.s3})`,
  },
  filterActions: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    gap: layout.controlGap,
    flexShrink: 0,
    maxWidth: "100%",
  },
  filterOptions: {
    display: "flex",
    flexWrap: "wrap",
    // In the Dock a longer selection must not push the results down a row.
    flexBasis: { default: "auto", "@container (max-width: 600px)": "100%" },
    gap: layout.controlGap,
    alignItems: "center",
    minWidth: 0,
  },
  meta: {
    margin: 0,
    color: color.muted,
    minWidth: 0,
    overflowWrap: "anywhere",
    textWrap: "pretty",
  },
  context: { marginTop: space.s2, minWidth: 0 },
  hostedContext: { marginTop: 0 },
  section: {
    display: "flex",
    flexDirection: "column",
    gap: layout.contentGap,
    minWidth: 0,
  },
  sectionHeading: {
    margin: 0,
    fontWeight: weight.semibold,
    color: color.muted,
    minWidth: 0,
  },
  sectionHead: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    justifyContent: "space-between",
    columnGap: space.s4,
    rowGap: space.s2,
    minWidth: 0,
    // Closer to its rows, which bring their own space, than to what is above.
    marginBlockEnd: {
      default: null,
      ':has(+ [data-slot="record-list"] > :first-child:not([data-slot="disclosure"]))': `calc(-1 * ${layout.rowPadding})`,
    },
  },
  sectionCopy: {
    display: "grid",
    gap: space.s1,
    minWidth: 0,
    flex: "1 1 12rem",
  },
  footer: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    justifyContent: "space-between",
    gap: layout.contentGap,
    minWidth: 0,
    paddingBlockStart: space.s1,
  },
});

export type PanelDensity = "compact" | "page";

const PanelHostContext = createContext<PanelDensity | null>(null);

export function closestPanelBody(element: Element): HTMLElement | null {
  return element.closest<HTMLElement>('[data-slot="panel-body"]');
}

export function usePanelHostDensity(): PanelDensity | null {
  return useContext(PanelHostContext);
}

export function PanelHost({
  density = "compact",
  children,
}: {
  density?: PanelDensity;
  children: ReactNode;
}) {
  return <PanelHostContext value={density}>{children}</PanelHostContext>;
}

/**
 * The column a hosted panel would have, for what stands in its place. Inside a
 * panel, or without a host, it adds nothing.
 */
export function PanelStandIn(
  props: Omit<ComponentPropsWithRef<"div">, "className" | "style">,
) {
  const density = useContext(PanelHostContext);
  const inPanel = useContext(FeedbackSlot) !== null;
  if (density === null || inPanel) return <div {...props} />;
  return (
    <div {...stylex.props(styles.standIn)}>
      <div
        {...props}
        {...stylex.props(
          styles.content,
          density === "compact" && styles.compactContent,
        )}
      />
    </div>
  );
}

type PanelBodyPosition = number | "end";

interface PanelBodyLayoutProps {
  viewport: RefObject<HTMLDivElement | null> | undefined;
  scrollKey: object | undefined;
  compact: boolean;
  visible: boolean;
  children: ReactNode;
}

interface PanelBodySnapshot {
  body: HTMLDivElement;
  position: PanelBodyPosition;
  fromBookmark: boolean;
}

interface PanelBodyFrame {
  width: number;
  height: number;
  limit: number;
  top: number;
}

interface PanelBodyReading extends PanelBodyFrame {
  position: PanelBodyPosition;
}

interface PanelBodyTracking {
  body: HTMLDivElement;
  scrollKey: object | undefined;
  settled?: PanelBodyReading;
  stop(): void;
}

const SCROLL_EDGE_TOLERANCE = 1;

function panelBodyFrame(body: HTMLDivElement): PanelBodyFrame {
  const {
    clientWidth: width,
    clientHeight: height,
    scrollHeight,
    scrollTop: top,
  } = body;
  return { width, height, limit: Math.max(0, scrollHeight - height), top };
}

function nativePanelPosition({
  limit,
  top,
}: PanelBodyFrame): PanelBodyPosition {
  if (limit === 0 || top <= 0) return 0;
  return limit - top <= SCROLL_EDGE_TOLERANCE ? "end" : top;
}

function samePanelBodySize(left: PanelBodyFrame, right: PanelBodyFrame) {
  return left.width === right.width && left.height === right.height;
}

function movedPanelBody(left: PanelBodyFrame, right: PanelBodyFrame) {
  return Math.abs(left.top - right.top) > SCROLL_EDGE_TOLERANCE;
}

function positionPanelBody(
  body: HTMLDivElement,
  frame: PanelBodyFrame,
  position: PanelBodyPosition,
) {
  const top =
    position === "end" ? frame.limit : Math.min(position, frame.limit);
  if (Math.abs(frame.top - top) > SCROLL_EDGE_TOLERANCE) {
    body.scrollTo({ top, behavior: "instant" });
  }
}

function heldPanelPosition(position: PanelBodyPosition, frame: PanelBodyFrame) {
  return position === "end"
    ? frame.limit === 0
    : position > frame.limit || position - frame.top > SCROLL_EDGE_TOLERANCE;
}

function panelPositionAtSameWidth(
  settled: PanelBodyReading,
  frame: PanelBodyFrame,
): PanelBodyPosition {
  // A content change can move the end while the native offset stays put.
  return heldPanelPosition(settled.position, settled) &&
    !movedPanelBody(settled, frame)
    ? settled.position
    : nativePanelPosition(frame);
}

function panelPositionAfterReflow(
  body: HTMLDivElement,
  frame: PanelBodyFrame,
  position: PanelBodyPosition,
  fromBookmark: boolean,
): PanelBodyPosition {
  if (
    position === "end" ||
    position === 0 ||
    (fromBookmark && position <= frame.limit)
  ) {
    positionPanelBody(body, frame, position);
    return position;
  }
  if (fromBookmark || frame.limit === 0) return position;
  // An interior native offset may represent the browser's reading anchor.
  return position > frame.limit &&
    Math.abs(frame.top - frame.limit) <= SCROLL_EDGE_TOLERANCE
    ? position
    : nativePanelPosition(frame);
}

class PanelBodyLayout extends Component<
  PanelBodyLayoutProps,
  unknown,
  PanelBodySnapshot | null
> {
  private tracking?: PanelBodyTracking;

  override componentDidMount() {
    this.observeBody(null);
  }

  // Explicit presentation can clamp the old offset in the mutation phase.
  override getSnapshotBeforeUpdate(
    previous: PanelBodyLayoutProps,
  ): PanelBodySnapshot | null {
    const { viewport, scrollKey, compact, visible } = this.props;
    if (
      !visible ||
      !previous.visible ||
      previous.compact === compact ||
      previous.viewport !== viewport ||
      previous.scrollKey !== scrollKey
    ) {
      return null;
    }

    const body = viewport?.current;
    if (!body?.isConnected) return null;
    const frame = panelBodyFrame(body);
    if (frame.width <= 0 || frame.height <= 0) return null;
    const settled =
      this.tracking?.body === body ? this.tracking.settled : undefined;
    const position = settled
      ? samePanelBodySize(settled, frame)
        ? panelPositionAtSameWidth(settled, frame)
        : settled.position
      : nativePanelPosition(frame);
    if (position === 0 || (scrollKey === undefined && position !== "end")) {
      return null;
    }
    return {
      body,
      position,
      fromBookmark: heldPanelPosition(position, frame),
    };
  }

  override componentDidUpdate(
    previous: PanelBodyLayoutProps,
    _state: unknown,
    snapshot: PanelBodySnapshot | null,
  ) {
    const { viewport, scrollKey, compact, visible } = this.props;
    if (
      this.tracking &&
      (!visible ||
        this.tracking.body !== viewport?.current ||
        this.tracking.scrollKey !== scrollKey ||
        previous.compact !== compact)
    ) {
      this.stopTracking();
    }
    this.observeBody(snapshot);
  }

  private observeBody(snapshot: PanelBodySnapshot | null) {
    if (this.tracking || !this.props.visible) return;
    const { viewport, scrollKey } = this.props;
    const body = viewport?.current;
    if (
      !body?.isConnected ||
      (scrollKey === undefined && snapshot?.body !== body)
    ) {
      return;
    }

    // A new observer for an explicit density change runs after host pane sizing.
    let densityMove = snapshot?.body === body ? snapshot : null;
    const observer = new ResizeObserver(() => {
      if (this.tracking !== tracking || !body.isConnected) return;
      const frame = panelBodyFrame(body);
      if (frame.width <= 0 || frame.height <= 0) return;
      const settled = tracking.settled;
      let position = nativePanelPosition(frame);
      if (densityMove) {
        position = panelPositionAfterReflow(
          body,
          frame,
          densityMove.position,
          densityMove.fromBookmark,
        );
        densityMove = null;
      } else if (settled && settled.width !== frame.width) {
        position = panelPositionAfterReflow(
          body,
          frame,
          settled.position,
          heldPanelPosition(settled.position, settled),
        );
      } else if (settled) {
        position = panelPositionAtSameWidth(settled, frame);
      }
      tracking.settled = { ...frame, top: body.scrollTop, position };
      if (scrollKey === undefined) this.stopTracking();
    });

    const onScroll = () => {
      const settled = tracking.settled;
      if (!settled) return;
      const frame = panelBodyFrame(body);
      // The browser can report a clamp before ResizeObserver sees the new width.
      if (!samePanelBodySize(settled, frame)) return;
      tracking.settled = {
        ...frame,
        position: panelPositionAtSameWidth(settled, frame),
      };
    };

    const tracking: PanelBodyTracking = {
      body,
      scrollKey,
      stop() {
        observer.disconnect();
        if (scrollKey !== undefined) {
          body.removeEventListener("scroll", onScroll);
        }
      },
    };
    this.tracking = tracking;
    if (scrollKey !== undefined) {
      body.addEventListener("scroll", onScroll, { passive: true });
    }
    observer.observe(body);
  }

  override componentWillUnmount() {
    this.stopTracking();
  }

  private stopTracking() {
    this.tracking?.stop();
    this.tracking = undefined;
  }

  override render() {
    return this.props.children;
  }
}

export interface PanelProps extends Omit<
  ComponentPropsWithRef<"section">,
  "children"
> {
  children: ReactNode;
  label: string;
  header?: ReactNode;
  controls?: ReactNode;
  footer?: ReactNode;
  /**
   * Names what the body shows, such as a section and its search. The body, or a
   * table that fills it, then scrolls under the controls, and each view comes
   * back where it was left.
   */
  view?: string;
  bodyViewportRef?: Ref<HTMLDivElement>;
  bodyViewportLabelledBy?: string;
  /**
   * A stable reading identity allows the body to follow its position through width changes.
   */
  bodyScrollKey?: object;
  /**
   * The body fills the panel up to its edges and scrolls by itself. With
   * `controls` only they reach the edges, over a body of the page's measure.
   */
  edgeToEdge?: boolean | "controls";
}

const FeedbackSlot = createContext<{
  outlet: RefObject<HTMLDivElement | null>;
  previous: RefObject<HTMLElement | null>;
  body: RefObject<HTMLElement | null>;
} | null>(null);

export function Panel({
  children,
  label,
  header,
  controls,
  footer,
  view,
  bodyViewportRef,
  bodyViewportLabelledBy,
  bodyScrollKey,
  edgeToEdge = false,
  ref,
  className,
  ...props
}: PanelProps) {
  const bounded =
    bodyViewportRef != null || view !== undefined || edgeToEdge === "controls";
  const filled = edgeToEdge === true;
  const namedBody = bounded && bodyViewportLabelledBy != null;
  const styled = stylex.props(
    styles.panel,
    type.uiMd,
    (bounded || filled) && styles.viewportPanel,
    Boolean(edgeToEdge) && styles.edgePanel,
  );
  const compact = useContext(PanelHostContext) === "compact";
  const visible = useContentVisible();
  const [places] = useState(() => new Map<string, number>());
  const views = useMemo(() => ({ view, places }), [view, places]);
  const { scroller: body, onScroll } = useViewPlace<HTMLDivElement>(
    BODY,
    views,
  );
  const attachBody = useSharedRef(body, bodyViewportRef);
  const outlet = useRef<HTMLDivElement>(null);
  const previous = useRef<HTMLElement>(null);
  const feedback = useMemo(() => ({ outlet, previous, body }), [body]);
  return (
    <section
      {...props}
      ref={ref}
      data-slot="panel"
      data-edge-to-edge={edgeToEdge ? "" : undefined}
      aria-label={label}
      {...styled}
      className={clsx(styled.className, className)}
    >
      <div
        onFocusCapture={({ target, currentTarget }) => {
          if (
            currentTarget.contains(target) &&
            !outlet.current?.contains(target)
          ) {
            previous.current = target;
          }
        }}
        {...stylex.props(
          styles.content,
          bounded && styles.viewportContent,
          compact && styles.compactContent,
          Boolean(edgeToEdge) && styles.edgeContent,
        )}
      >
        {edgeToEdge && header ? (
          <div {...stylex.props(styles.edgeHeader)}>{header}</div>
        ) : (
          header
        )}
        <HeadingLevel>
          {controls != null && (
            <div
              data-slot="panel-controls"
              {...stylex.props(
                styles.controls,
                compact && styles.compactControls,
                Boolean(edgeToEdge) && styles.edgeControls,
              )}
            >
              <SurfaceContext value>{controls}</SurfaceContext>
            </div>
          )}
          <div
            data-slot="panel-feedback"
            ref={outlet}
            {...stylex.props(
              styles.feedback,
              Boolean(edgeToEdge) && styles.edgeFeedback,
            )}
          />
          <PanelBodyLayout
            viewport={bounded ? body : undefined}
            scrollKey={bodyScrollKey}
            compact={compact}
            visible={visible}
          >
            <div
              ref={attachBody}
              data-slot="panel-body"
              role={namedBody ? "region" : undefined}
              aria-labelledby={namedBody ? bodyViewportLabelledBy : undefined}
              tabIndex={bounded ? (namedBody && !filled ? 0 : -1) : undefined}
              onScroll={onScroll}
              {...stylex.props(
                styles.body,
                bounded && !filled && styles.bodyViewport,
                filled && styles.edgeBody,
                edgeToEdge === "controls" && styles.edgePage,
              )}
            >
              <FeedbackSlot value={feedback}>
                <ViewsContext value={views}>{children}</ViewsContext>
              </FeedbackSlot>
            </div>
          </PanelBodyLayout>
          {footer}
        </HeadingLevel>
      </div>
    </section>
  );
}

export function PanelFeedback({ children }: { children: ReactNode }) {
  const slot = useContext(FeedbackSlot);
  const [host, setHost] = useState<HTMLDivElement | null>(null);
  useLayoutEffect(() => setHost(slot?.outlet.current ?? null), [slot]);
  return (
    host &&
    createPortal(<NoticeFocus value={slot}>{children}</NoticeFocus>, host)
  );
}

type PanelTitleSize = "sm" | "md" | "lg";

export function PanelHeader({
  title,
  description,
  context,
  size = "lg",
}: {
  title: ReactNode;
  description?: ReactNode;
  context?: ReactNode;
  size?: PanelTitleSize;
}) {
  const density = useContext(PanelHostContext);
  const hosted = density !== null;
  const compact = density === "compact";
  const headingOnly = !description && !context;
  const header = stylex.props(styles.header);
  return (
    <header
      data-slot="panel-header"
      {...header}
      className={clsx(header.className, hosted && headingOnly && "sr-only")}
    >
      <PanelTitle
        size={size}
        className={hosted && !headingOnly ? "sr-only" : undefined}
      >
        {title}
      </PanelTitle>
      {description && (
        <p
          {...stylex.props(styles.description, compact ? type.uiSm : type.uiMd)}
        >
          {description}
        </p>
      )}
      {context && (
        <div {...stylex.props(styles.context, hosted && styles.hostedContext)}>
          {context}
        </div>
      )}
    </header>
  );
}
export function Toolbar({
  children,
  label,
  actions,
  ref,
  tabIndex,
}: {
  children: ReactNode;
  label: string;
  actions?: ReactNode;
  ref?: Ref<HTMLDivElement>;
  tabIndex?: -1;
}) {
  return (
    <div
      ref={ref}
      tabIndex={tabIndex}
      role="group"
      aria-label={label}
      {...stylex.props(styles.toolbar, !!actions && styles.toolbarWithActions)}
    >
      {actions ? (
        <>
          <div {...stylex.props(styles.toolbarLead)}>{children}</div>
          <div {...stylex.props(styles.actions, styles.toolbarActions)}>
            {actions}
          </div>
        </>
      ) : (
        children
      )}
    </div>
  );
}
export interface FilterBarProps {
  label: string;
  /** Chooses among several lists. It comes first, as it decides what is searched. */
  lists?: ReactNode;
  search: Pick<
    SearchFieldProps,
    | "id"
    | "ref"
    | "disabled"
    | "placeholder"
    | "value"
    | "onValueChange"
    | "onKeyDown"
  > & { label: string; clearLabel: string };
  actions?: ReactNode;
  /** What narrows the list further. */
  children?: ReactNode;
}

export function FilterBar({
  label,
  lists,
  search: { label: searchLabel, ...query },
  actions,
  children,
}: FilterBarProps) {
  return (
    <SurfaceContext value>
      <div role="group" aria-label={label} {...stylex.props(styles.filters)}>
        {lists}
        <div {...stylex.props(styles.filterLead)}>
          <div {...stylex.props(styles.filterSearch)}>
            <SearchField {...query} aria-label={searchLabel} />
          </div>
          {actions && (
            <div {...stylex.props(styles.filterActions)}>{actions}</div>
          )}
        </div>
        {children && (
          <div {...stylex.props(styles.filterOptions)}>{children}</div>
        )}
      </div>
    </SurfaceContext>
  );
}
/**
 * Starts a column with a filled control (segmented, select) so its text, not its
 * fill, sits on the column edge; the fill bleeds by the list rows' inset.
 */
export function Hang({ children }: { children: ReactNode }) {
  return <div {...stylex.props(styles.hang)}>{children}</div>;
}
export function PanelTitle({
  children,
  size = "sm",
  className,
  ...props
}: ComponentPropsWithRef<"h1"> & { size?: PanelTitleSize }) {
  const Tag = useHeadingTag();
  const styled = stylex.props(
    styles.title,
    size === "lg"
      ? type.displayLg
      : size === "md"
        ? type.displayMd
        : type.displaySm,
  );
  return (
    <Tag {...props} {...styled} className={clsx(styled.className, className)}>
      {children}
    </Tag>
  );
}

export function PanelSection({
  title,
  description,
  actions,
  children,
  className,
  ...props
}: Omit<ComponentPropsWithRef<"section">, "title"> & {
  /** Leave it out while the section stands alone and the panel's title says it all. */
  title?: ReactNode;
  description?: ReactNode;
  actions?: ReactNode;
}) {
  const Tag = useHeadingTag();
  const styled = stylex.props(styles.section);
  return (
    <section
      {...props}
      {...styled}
      className={clsx(styled.className, className)}
    >
      {title && (
        <div {...stylex.props(styles.sectionHead)}>
          <div {...stylex.props(styles.sectionCopy)}>
            <Tag {...stylex.props(styles.sectionHeading, type.uiSm)}>
              {title}
            </Tag>
            {description && <Metadata>{description}</Metadata>}
          </div>
          {actions && <div {...stylex.props(styles.actions)}>{actions}</div>}
        </div>
      )}
      <HeadingLevel>{children}</HeadingLevel>
    </section>
  );
}

/** The middle of an `edgeToEdge` body, for what stands there alone. */
export function PanelCenter(props: ComponentPropsWithRef<"div">) {
  return <div {...props} {...stylex.props(styles.center)} />;
}

export function PanelFooter({ children }: { children: ReactNode }) {
  return <footer {...stylex.props(styles.footer)}>{children}</footer>;
}

export function ListRow({
  children,
  variant = "row",
  className,
  ref,
  ...props
}: ComponentPropsWithRef<"article"> & { variant?: "row" | "card" }) {
  const styled = stylex.props(
    styles.row,
    variant === "card" && CARD_SURFACE.face,
  );
  return (
    <article
      {...props}
      ref={useSharedRef(bequeathFocus, ref)}
      {...styled}
      className={clsx(styled.className, className)}
    >
      {children}
    </article>
  );
}
export function Metadata({
  children,
  className,
  ...props
}: ComponentPropsWithRef<"p">) {
  const styled = stylex.props(styles.meta, type.uiSm);
  return (
    <p {...props} {...styled} className={clsx(styled.className, className)}>
      {children}
    </p>
  );
}
