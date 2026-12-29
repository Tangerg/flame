import * as stylex from "@stylexjs/stylex";
import {
  Fragment,
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type ReactElement,
  type KeyboardEvent,
} from "react";
import { ChevronLeft, ChevronRight, X } from "@flame/icons/react";
import { Button } from "./button";
import { useFocusReturn } from "./focus";
import { ImageViewport, isImageCameraTarget } from "./image-viewport";
import {
  type ImageSource,
  type ImageViewportLabels,
  mediaButton,
} from "./zoom-surface";
import { isImeKey } from "./keyboard";
import { LightboxDialog, type LightboxDialogProps } from "./lightbox-dialog";
import { Notice } from "./notice";
import { ScrollRegion } from "./scroll-region";
import { color, radius, space, surface, type } from "./tokens.stylex";
import { Tooltip } from "./tooltip";
import { Icon, type IconGlyph } from "./font-scale";

/** Viewport controls plus the preview description and close action. */
export interface ImagePreviewLabels extends ImageViewportLabels {
  close: string;
  description: string;
}

/** Preview labels with actions for moving between images. */
export interface GalleryLabels extends ImagePreviewLabels {
  previous: string;
  next: string;
}

/** The ID identifies an image across changes to the gallery order. */
export interface GalleryImage extends ImageSource {
  readonly id: string;
}

/** Tracks a gallery image by ID and remembers where focus should return. */
export function useImageSelection(
  images: readonly GalleryImage[],
  labels: GalleryLabels | undefined,
) {
  const focus = useFocusReturn();
  const [selected, setSelected] = useState<string>();
  const index = images.findIndex((image) => image.id === selected);
  const image = images[index];
  if (selected !== undefined && !image) setSelected(undefined);
  return {
    show(id: string, origin: HTMLElement) {
      focus.openedFrom(origin);
      setSelected(id);
    },
    gallery: {
      image,
      label: image?.alt || image?.title || "",
      open: !!image,
      onOpenChange(open: boolean) {
        if (!open) setSelected(undefined);
      },
      finalFocus: focus.finalFocus,
      navigation: labels && {
        index,
        count: images.length,
        previousLabel: labels.previous,
        nextLabel: labels.next,
        onIndexChange: (next: number) => setSelected(images[next]?.id),
      },
    },
  };
}

const styles = stylex.create({
  frame: {
    display: "flex",
    width: "100%",
    height: "100%",
    minWidth: 0,
    minHeight: 0,
    flexDirection: "column",
    color: color.onMedia,
  },
  header: {
    display: "flex",
    alignItems: "flex-start",
    flexShrink: 0,
    minWidth: 0,
    gap: space.s1,
    paddingBlock: space.s2,
    paddingInlineStart: `max(${space.s3}, var(--window-controls-gutter, 0px))`,
    paddingInlineEnd: space.s3,
  },
  identity: {
    flex: 1,
    minWidth: 0,
    maxHeight: "25dvh",
    whiteSpace: "pre-wrap",
    overflowWrap: "anywhere",
    paddingBlock: space.s2,
    userSelect: "text",
    overscrollBehavior: "contain",
  },
  feedback: {
    maxHeight: "25dvh",
    marginInline: space.s3,
    borderRadius: radius.lg,
    backgroundColor: surface.canvas,
  },
  pages: { display: "flex", alignItems: "center", gap: space.s1 },
  position: {
    whiteSpace: "nowrap",
    fontVariantNumeric: "tabular-nums",
    paddingInline: space.s1,
  },
});

interface Navigation {
  index: number;
  count: number;
  previousLabel: string;
  nextLabel: string;
  onIndexChange(index: number): void;
}

interface ImageAction {
  label: string;
  icon?: IconGlyph;
  isPending?: boolean;
  disabled?: boolean;
  onClick(): void;
  failure?: {
    title?: string;
    message: string;
    action?: { label: string; onClick(): void };
  };
}

type GalleryProps = Pick<
  LightboxDialogProps,
  "open" | "onOpenChange" | "trigger" | "renderEntry" | "finalFocus"
> & {
  image: ImageSource | undefined;
  label: string;
  labels: ImagePreviewLabels;
  navigation?: Navigation;
  action?: ImageAction;
};

/** Shows one selected image with navigation provided by the caller. */
export function ImageGallery({
  image,
  label,
  labels,
  navigation,
  action,
  ...dialog
}: GalleryProps) {
  const description = useRef<HTMLSpanElement>(null);
  const actionButton = useRef<HTMLButtonElement>(null);
  const failureId = useId();
  const failure = action?.failure;
  const actionProps = {
    ref: actionButton,
    "aria-describedby": failure ? failureId : undefined,
    isPending: action?.isPending,
    disabled: action?.disabled,
    onClick: action?.onClick,
  };
  const pages = navigation && navigation.count > 1 ? navigation : undefined;
  useLayoutEffect(() => {
    if (dialog.open && description.current) description.current.scrollTop = 0;
  }, [label, pages?.index, dialog.open]);

  function navigate(event: KeyboardEvent<HTMLDivElement>) {
    if (
      !pages ||
      event.defaultPrevented ||
      event.altKey ||
      event.metaKey ||
      event.ctrlKey ||
      event.shiftKey ||
      isImeKey(event.nativeEvent) ||
      isImageCameraTarget(event.target) ||
      ((event.key === "Home" || event.key === "End") &&
        event.target instanceof HTMLElement &&
        event.target.scrollHeight > event.target.clientHeight)
    ) {
      return;
    }
    let index = pages.index;
    switch (event.key) {
      case "ArrowLeft":
        index--;
        break;
      case "ArrowRight":
        index++;
        break;
      case "Home":
        index = 0;
        break;
      case "End":
        index = pages.count - 1;
        break;
      default:
        return;
    }
    event.preventDefault();
    if (index >= 0 && index < pages.count && index !== pages.index) {
      pages.onIndexChange(index);
    }
  }

  const control = {
    variant: "ghost",
    isIconOnly: true,
    size: "lg",
    ...stylex.props(mediaButton.tray),
  } as const;
  return (
    <LightboxDialog {...dialog} onKeyDown={navigate} title={label} kind="media">
      <div {...stylex.props(styles.frame)}>
        <div {...stylex.props(styles.header)}>
          <ScrollRegion
            ref={description}
            as="span"
            label={labels.description}
            styles={[styles.identity, type.uiSm]}
          >
            {/* WebKit needs a new text node to repaint a changed caption. */}
            <Fragment key={pages?.index}>{label}</Fragment>
          </ScrollRegion>
          {action &&
            (action.icon ? (
              <Tooltip.Button
                {...control}
                {...actionProps}
                aria-label={action.label}
              >
                <Icon glyph={action.icon} />
              </Tooltip.Button>
            ) : (
              <Button {...actionProps} variant="primary">
                {action.label}
              </Button>
            ))}
          <Tooltip.Button
            {...control}
            aria-label={labels.close}
            onClick={() => dialog.onOpenChange(false)}
          >
            <Icon glyph={X} />
          </Tooltip.Button>
        </div>
        {failure && (
          <ScrollRegion
            label={failure.title ?? failure.message}
            styles={styles.feedback}
          >
            <Notice
              id={failureId}
              status="danger"
              title={failure.title}
              action={
                failure.action && {
                  ...failure.action,
                  finalFocus: actionButton,
                }
              }
            >
              {failure.message}
            </Notice>
          </ScrollRegion>
        )}
        {image && (
          <ImageViewport
            image={image}
            label={label}
            labels={labels}
            navigation={
              pages && (
                <div {...stylex.props(styles.pages)}>
                  <Tooltip.Button
                    {...control}
                    aria-label={pages.previousLabel}
                    aria-keyshortcuts="ArrowLeft"
                    onClick={() => pages.onIndexChange(pages.index - 1)}
                    disabled={pages.index === 0}
                    focusableWhenDisabled
                  >
                    <Icon glyph={ChevronLeft} />
                  </Tooltip.Button>
                  <span
                    role="status"
                    {...stylex.props(type.uiSm, styles.position)}
                  >
                    {pages.index + 1} / {pages.count}
                  </span>
                  <Tooltip.Button
                    {...control}
                    aria-label={pages.nextLabel}
                    aria-keyshortcuts="ArrowRight"
                    onClick={() => pages.onIndexChange(pages.index + 1)}
                    disabled={pages.index === pages.count - 1}
                    focusableWhenDisabled
                  >
                    <Icon glyph={ChevronRight} />
                  </Tooltip.Button>
                </div>
              )
            }
          />
        )}
      </div>
    </LightboxDialog>
  );
}

type ImagePreviewProps = Pick<
  ImageSource,
  "src" | "alt" | "width" | "height"
> & {
  label: string;
  labels: ImagePreviewLabels;
  trigger: ReactElement;
};

/** Opens a single image from the supplied trigger. */
export function ImagePreview({
  src,
  alt,
  width,
  height,
  label,
  labels,
  trigger,
}: ImagePreviewProps) {
  const [open, setOpen] = useState(false);
  return (
    <ImageGallery
      open={open}
      onOpenChange={setOpen}
      image={{ src, alt, width, height }}
      label={label}
      labels={labels}
      trigger={trigger}
    />
  );
}
