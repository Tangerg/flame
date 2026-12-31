import * as stylex from "@stylexjs/stylex";
import { useId, useRef, type ReactElement, type ReactNode } from "react";
import { Modal, type ModalContainerProps } from "../basic/modal";
import { MEDIA_SURFACE } from "../control-surface";
import { scrollReaderWithLocalArrow } from "../reader-selection";
import { ScrollRegion } from "../basic/scroll-region";
import { lightbox } from "./lightbox-dialog.stylex";
import { layout, space, surface } from "../tokens.stylex";

const styles = stylex.create({
  backdrop: { cursor: "zoom-out" },
  dialog: { cursor: "auto" },
  figure: {
    width: "fit-content",
    maxWidth: "min(1400px, 100%)",
    overflow: "auto",
  },
  document: {
    width: "fit-content",
    minWidth: `min(calc(${layout.readingWidth} + 2 * ${layout.cardPadding}), 80vw)`,
    maxWidth: "min(1400px, 100%)",
    paddingInline: 0,
    paddingBlockEnd: 0,
  },
  documentHeader: {
    position: "relative",
    flexShrink: 0,
    paddingInlineStart: `calc(${layout.controlGap} + ${lightbox.documentInset})`,
    // The dialog leaves its edges to the document, so the close button stands on this line.
    paddingInlineEnd: space.s12,
    paddingBlockEnd: layout.contentGap,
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
  documentBody: {
    minHeight: 0,
    outline: "none",
    overscrollBehavior: "contain",
    marginInline: layout.controlGap,
    paddingInline: lightbox.documentInset,
    paddingBlockEnd: space.s6,
    scrollPaddingBlock: layout.controlGap,
  },
  edgeToEdge: { paddingInline: 0 },
  media: { padding: 0 },
});

interface LightboxBaseProps extends Pick<
  ModalContainerProps,
  "finalFocus" | "onKeyDown"
> {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  trigger?: ReactElement;
  /** Places the trigger, or what stands there while there is nothing to enlarge. */
  renderEntry?: (trigger: ReactElement | undefined) => ReactNode;
  title: ReactNode;
  children: ReactNode;
  styles?: stylex.StyleXArray<stylex.StyleXStyles | null | false>;
}

export type LightboxDialogProps = LightboxBaseProps &
  (
    | {
        kind?: "figure" | "media";
        initialFocus?: ModalContainerProps["initialFocus"];
      }
    | {
        kind: "document";
        closeLabel: string;
        contentLabel: string;
        contentDirection?: "ltr" | "rtl";
        /** Set for content that keeps its own words clear of the edges. */
        edgeToEdge?: boolean;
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
    styles: extra,
  } = props;
  const kind = props.kind ?? "figure";
  const entryId = useId();
  const popupRef = useRef<HTMLDivElement>(null);
  const documentRef = useRef<HTMLDivElement>(null);

  function initialDocumentFocus() {
    const viewport = documentRef.current;
    if (open && props.kind === "document") props.prepareDocument?.(viewport);
    return viewport;
  }

  // A decorated entry can restore its trigger while the same popup is open.
  const entry = trigger && (
    <Modal.Trigger id={renderEntry ? entryId : undefined} render={trigger} />
  );
  return (
    <Modal open={open} onOpenChange={onOpenChange}>
      {() => (
        <>
          {renderEntry ? renderEntry(entry) : entry}
          <Modal.Backdrop {...stylex.props(styles.backdrop)}>
            <Modal.Container
              ref={popupRef}
              size={kind === "media" ? "full" : undefined}
              initialFocus={
                props.kind === "document"
                  ? initialDocumentFocus
                  : (props.initialFocus ?? popupRef)
              }
              finalFocus={finalFocus}
              onKeyDown={onKeyDown}
            >
              <Modal.Dialog
                {...stylex.props(
                  styles.dialog,
                  styles[kind],
                  kind === "media" && MEDIA_SURFACE.field,
                  extra,
                )}
              >
                {props.kind === "document" ? (
                  <>
                    <Modal.CloseTrigger aria-label={props.closeLabel} />
                    <Modal.Header {...stylex.props(styles.documentHeader)}>
                      <Modal.Heading>{title}</Modal.Heading>
                    </Modal.Header>
                    <ScrollRegion
                      ref={documentRef}
                      dir={props.contentDirection}
                      label={props.contentLabel}
                      data-focus-inset=""
                      styles={[
                        styles.documentBody,
                        props.edgeToEdge && styles.edgeToEdge,
                      ]}
                      onKeyDown={(event) => {
                        if (
                          event.key === "ArrowUp" ||
                          event.key === "ArrowDown"
                        ) {
                          scrollReaderWithLocalArrow(event);
                        }
                      }}
                    >
                      {children}
                    </ScrollRegion>
                  </>
                ) : (
                  <>
                    <Modal.Heading className="sr-only">{title}</Modal.Heading>
                    {children}
                  </>
                )}
              </Modal.Dialog>
            </Modal.Container>
          </Modal.Backdrop>
        </>
      )}
    </Modal>
  );
}
