import * as stylex from "@stylexjs/stylex";
import {
  useEffectEvent,
  useId,
  useLayoutEffect,
  useRef,
  type ComponentProps,
  type KeyboardEventHandler,
  type ReactElement,
  type ReactNode,
} from "react";
import { clsx as cn } from "clsx";
import { layout, space, surface, type, weight } from "./tokens.stylex";
import { Dialog as DialogPrimitive } from "@base-ui/react/dialog";
import { ScrollRegion } from "./scroll-region";
import { scrollReaderWithLocalArrow } from "./reader-selection";
import { useContentVisible } from "./content-visibility";
import { MODAL_SCRIM, modalPanel } from "./floating-surface";
import { CloseButton } from "./close-button";

const styles = stylex.create({
  figure: {
    width: "fit-content",
    maxHeight: "90vh",
    maxWidth: "min(1400px, 95vw)",
    overflow: "auto",
    padding: space.s6,
  },
  document: {
    display: "flex",
    flexDirection: "column",
    width: "fit-content",
    minWidth: `min(calc(${layout.readingWidth} + 2 * ${layout.cardPadding}), 80vw)`,
    maxWidth: `min(1400px, 100vw - 2 * ${layout.pageGutter})`,
    maxHeight: "90vh",
    overflow: "hidden",
    padding: 0,
  },
  documentHeader: {
    position: "relative",
    display: "flex",
    alignItems: "center",
    gap: layout.contentGap,
    minWidth: 0,
    flexShrink: 0,
    paddingInline: layout.cardPadding,
    paddingBlockStart: layout.cardPadding,
    paddingBlockEnd: layout.fieldGap,
    // Keep the reader focus mark clear of sticky headers and horizontal scroll.
    ":has(+ [role='region']:focus-visible)": {
      "::after": {
        content: '""',
        position: "absolute",
        insetInlineStart: space.s1,
        insetBlockStart: `calc(100% + ${space.s2})`,
        height: "var(--control-height-sm)",
        borderInlineStartWidth: 2,
        borderInlineStartStyle: "solid",
        borderInlineStartColor: surface.controlEdge,
        borderRadius: "var(--shape-pill)",
        pointerEvents: "none",
      },
    },
  },
  documentTitle: {
    flex: 1,
    minWidth: 0,
    margin: 0,
    fontWeight: weight.semibold,
    overflowWrap: "anywhere",
    textWrap: "balance",
  },
  documentBody: {
    minHeight: 0,
    overscrollBehavior: "contain",
    marginInline: layout.controlGap,
    "--document-inset": `calc(${layout.cardPadding} - ${layout.controlGap})`,
    paddingInline: "var(--document-inset)",
    paddingBlockStart: 0,
    paddingBlockEnd: layout.cardPadding,
    scrollPaddingBlock: layout.controlGap,
  },
  media: {
    width: "100vw",
    height: "100dvh",
    maxHeight: "none",
    maxWidth: "none",
    overflow: "hidden",
    borderRadius: 0,
    backgroundColor: surface.mediaField,
    boxShadow: "none",
    padding: 0,
  },
  dismiss: { cursor: "zoom-out" },
});

interface LightboxBaseProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onKeyDown?: KeyboardEventHandler<HTMLDivElement>;
  finalFocus?: ComponentProps<typeof DialogPrimitive.Popup>["finalFocus"];
  trigger?: ReactElement;
  renderEntry?: (trigger: ReactElement | undefined) => ReactNode;
  title: ReactNode;
  children: ReactNode;
  className?: string;
  styles?: stylex.StyleXArray<stylex.StyleXStyles | null | false>;
}

export type LightboxDialogProps = LightboxBaseProps &
  (
    | {
        kind?: "figure" | "media";
        initialFocus?: ComponentProps<
          typeof DialogPrimitive.Popup
        >["initialFocus"];
      }
    | {
        kind: "document";
        closeLabel: string;
        contentLabel: string;
        contentDirection?: "ltr" | "rtl";
        prepareDocument?: (viewport: HTMLDivElement | null) => void;
      }
  );

export function LightboxDialog(props: LightboxDialogProps) {
  const {
    open,
    onOpenChange,
    onKeyDown,
    finalFocus,
    trigger,
    renderEntry,
    title,
    children,
    className,
    styles: extra,
  } = props;
  const kind = props.kind ?? "figure";
  const panel = stylex.props(modalPanel(), styles[kind], extra);
  const entryId = useId();
  const popupRef = useRef<HTMLDivElement>(null);
  const documentRef = useRef<HTMLDivElement>(null);
  const visible = useContentVisible();
  const retired = open && !visible;
  const retire = useEffectEvent(() => {
    const popup = popupRef.current;
    const active = popup?.ownerDocument.activeElement;
    // Release owned portal focus before the host delivers its new presentation.
    if (active instanceof HTMLElement && popup?.contains(active)) active.blur();
    onOpenChange(false);
  });
  useLayoutEffect(() => {
    if (retired) retire();
  }, [retired]);

  function initialDocumentFocus() {
    const viewport = documentRef.current;
    if (open && visible && props.kind === "document") {
      props.prepareDocument?.(viewport);
    }
    return viewport;
  }

  // A decorated entry can restore its trigger while the same popup is open.
  const entry = trigger ? (
    <DialogPrimitive.Trigger
      id={renderEntry ? entryId : undefined}
      render={trigger}
    />
  ) : undefined;
  return (
    <DialogPrimitive.Root open={open && visible} onOpenChange={onOpenChange}>
      {renderEntry ? renderEntry(entry) : entry}
      <DialogPrimitive.Portal>
        <DialogPrimitive.Backdrop
          {...stylex.props(MODAL_SCRIM, styles.dismiss)}
        />
        <DialogPrimitive.Popup
          ref={popupRef}
          initialFocus={
            props.kind === "document"
              ? initialDocumentFocus
              : (props.initialFocus ?? popupRef)
          }
          finalFocus={visible ? finalFocus : false}
          tabIndex={-1}
          aria-describedby={undefined}
          onKeyDown={onKeyDown}
          {...panel}
          className={cn(panel.className, className)}
        >
          {props.kind === "document" ? (
            <>
              <div {...stylex.props(styles.documentHeader)}>
                <DialogPrimitive.Title
                  {...stylex.props(styles.documentTitle, type.displaySm)}
                >
                  {title}
                </DialogPrimitive.Title>
                <DialogPrimitive.Close
                  render={<CloseButton aria-label={props.closeLabel} />}
                />
              </div>
              <ScrollRegion
                ref={documentRef}
                dir={props.contentDirection}
                label={props.contentLabel}
                data-chrome-focus=""
                data-focus-inset=""
                styles={styles.documentBody}
                onKeyDown={(event) => {
                  if (event.key === "ArrowUp" || event.key === "ArrowDown") {
                    scrollReaderWithLocalArrow(event);
                  }
                }}
              >
                {children}
              </ScrollRegion>
            </>
          ) : (
            <>
              <DialogPrimitive.Title className="sr-only">
                {title}
              </DialogPrimitive.Title>
              {children}
            </>
          )}
        </DialogPrimitive.Popup>
      </DialogPrimitive.Portal>
    </DialogPrimitive.Root>
  );
}
