import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import {
  createContext,
  useContext,
  useLayoutEffect,
  useRef,
  useState,
  type ComponentPropsWithRef,
  type ReactNode,
  type Ref,
  type RefObject,
} from "react";
import { createPortal } from "react-dom";
import { useContentVisible } from "../content-visibility";
import { focusBar, focusBarAlong } from "../focus-bar";
import { HeadingLevel, useHeadingTag } from "../heading-level";
import { Metadata } from "./metadata";
import { noticeMark } from "./notice.stylex";
import { NoticeFocus } from "../notice-focus";
import { PanelBodyLayout } from "./panel-body-layout";
import { recordMark } from "./records.stylex";
import { useSharedRef } from "../shared-ref";
import { SurfaceContext } from "../surface-context";
import { BODY, usePlaceIn, ViewsContext } from "../view-places";
import {
  color,
  edge,
  font,
  layout,
  leading,
  radius,
  room,
  space,
  type,
  weight,
} from "../tokens.stylex";

const styles = stylex.create({
  panel: {
    width: "100%",
    maxWidth: layout.pageWidth,
    marginInline: "auto",
    minHeight: "100%",
    flexShrink: 0,
    color: color.foreground,
    fontFamily: font.sans,
    lineHeight: leading.body,
    minWidth: 0,
    overflowWrap: "anywhere",
  },
  reading: {
    "--layout-page-width": layout.readingWidth,
    "--layout-section-gap": space.s8,
  },
  standIn: {
    width: "100%",
    maxWidth: layout.pageWidth,
    marginInline: "auto",
  },
  content: {
    display: "flex",
    flexDirection: "column",
    gap: layout.sectionGap,
    width: "100%",
    minWidth: 0,
    // The wide margins come with a width of 600 pixels.
    paddingInline: `clamp(${layout.compactGutter}, 100% - (600px - ${layout.pageGutter}), ${layout.pageGutter})`,
    [room.panelBlock]: layout.pageBlock,
    paddingBlock: room.panelBlock,
  },
  compactContent: {
    gap: layout.contentGap,
    paddingInline: layout.compactGutter,
    [room.panelBlock]: layout.compactGutter,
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
    [room.panelBlock]: "0px",
  },
  edgeHeader: { paddingInline: layout.edgeGutter },
  edgeControls: {
    gap: layout.controlGap,
    paddingInline: layout.edgeGutter,
    paddingBlock: space.s1_5,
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
    paddingBlockEnd: room.panelBlock,
    borderRadius: radius.row,
    "::before": {
      insetBlockStart: space.s2,
      marginBlockEnd: `calc(-1 * (var(--control-height-sm) + ${layout.sectionGap}))`,
      marginInlineStart: `calc(-1 * ${space.s3})`,
    },
  },
  feedback: {
    // Without a notice it takes no room.
    display: {
      default: "contents",
      [`:has(> ${noticeMark.box})`]: "grid",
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
  description: {
    margin: 0,
    color: color.muted,
    maxWidth: "60ch",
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
    // Closer to its rows, which bring their own space, than to what is above, and still
    // clear of the fill of the first one.
    marginBlockEnd: {
      default: null,
      [`:has(+ ${recordMark.list})`]: `max(${space.s1} - ${layout.contentGap}, -1 * ${layout.rowPadding})`,
    },
  },
  sectionCopy: {
    display: "grid",
    gap: space.s1,
    minWidth: 0,
    flex: "1 1 12rem",
  },
  sectionActions: {
    "--ghost-hang-end": 1,
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    gap: layout.controlGap,
    minWidth: 0,
    minHeight: layout.controlHeightSm,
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

/** The panel that an element stands in. */
export function closestPanel(element: Element): HTMLElement | null {
  return element.closest<HTMLElement>('[data-slot="panel"]');
}

export function closestPanelBody(element: Element): HTMLElement | null {
  return element.closest<HTMLElement>('[data-slot="panel-body"]');
}

/** The body of a panel, if it can take the focus. */
export function focusablePanelBody(panel: Element): HTMLElement | null {
  return panel.querySelector<HTMLElement>('[data-slot="panel-body"][tabindex]');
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

export interface PanelProps extends Omit<
  ComponentPropsWithRef<"section">,
  "children"
> {
  children: ReactNode;
  label: string;
  header?: ReactNode;
  controls?: ReactNode;
  footer?: ReactNode;
  /** `reading` is as narrow as a text, with its sections further apart. */
  measure?: "page" | "reading";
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

/** For the element that scrolls a panel which has no body of its own to scroll. */
export const panelViewport = stylex.create({
  scroller: {
    display: "flex",
    flex: 1,
    flexDirection: "column",
    minWidth: 0,
    minHeight: 0,
    overflowY: "auto",
    overscrollBehavior: "contain",
  },
  // What scrolls stays clear of the ring inside the edge. A panel up to the edges scrolls by itself.
  edge: {
    borderWidth: { default: edge.focusInset, ":has([data-edge-to-edge])": 0 },
    borderStyle: "solid",
    borderColor: "transparent",
  },
});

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
  measure = "page",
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
    measure === "reading" && styles.reading,
    (bounded || filled) && styles.viewportPanel,
    Boolean(edgeToEdge) && styles.edgePanel,
  );
  const compact = useContext(PanelHostContext) === "compact";
  const visible = useContentVisible();
  const [places] = useState(() => new Map<string, number>());
  const views = { view, places };
  const { scroller: body, onScroll } = usePlaceIn<HTMLDivElement>(views, BODY);
  const attachBody = useSharedRef(body, bodyViewportRef);
  const outlet = useRef<HTMLDivElement>(null);
  const previous = useRef<HTMLElement>(null);
  const feedback = { outlet, previous, body };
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
                bounded &&
                  !filled && [
                    focusBar.pane,
                    focusBarAlong.self,
                    styles.bodyViewport,
                  ],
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
  /** `false` keeps their room where they come and go. */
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
          {actions != null && (
            <div {...stylex.props(styles.sectionActions)}>{actions}</div>
          )}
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
