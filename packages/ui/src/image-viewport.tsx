import * as stylex from "@stylexjs/stylex";
import { useLayoutEffect, useRef, type ReactNode } from "react";
import {
  TransformComponent,
  TransformWrapper,
  useControls,
  useTransformComponent,
  type ReactZoomPanPinchContentRef,
} from "react-zoom-pan-pinch";
import { FitToView, ZoomIn, ZoomOut } from "@flame/icons/react";
import { selectionDurationMs } from "./selection-motion";
import {
  color,
  radius,
  space,
  surface,
  type as typeStep,
} from "./tokens.stylex";
import { Tooltip } from "./tooltip";
import { Icon } from "./font-scale";
export interface ImageSource {
  readonly src: string;
  readonly alt: string;
  readonly title?: string;
  readonly width?: number;
  readonly height?: number;
}
export interface ImageViewportLabels {
  zoomIn: string;
  zoomOut: string;
  fit: string;
  actualSize: string;
}
const styles = stylex.create({
  frame: {
    display: "flex",
    flexDirection: "column",
    flex: 1,
    minWidth: 0,
    minHeight: 0,
    backgroundColor: surface.mediaField,
  },
  image: {
    display: "block",
    maxWidth: "none",
    maxHeight: "none",
    borderRadius: radius.lg,
  },
  controls: {
    display: "flex",
    alignItems: "center",
    gap: space.s1,
  },
  tray: {
    display: "flex",
    alignItems: "center",
    justifyContent: "center",
    flexWrap: "wrap",
    flexShrink: 0,
    columnGap: space.s6,
    rowGap: space.s1,
    paddingBlockStart: space.s1,
    paddingBlockEnd: space.s3,
    color: color.onMedia,
  },
  zoomReset: {
    fontVariantNumeric: "tabular-nums",
    minWidth: space.s16,
  },
});
export const mediaButton = stylex.create({
  tray: {
    "--button-fg": color.onMedia,
    "--button-bg-hover": `color-mix(in srgb, ${color.onMedia} 12%, transparent)`,
    "--button-bg-pressed": `color-mix(in srgb, ${color.onMedia} 16%, transparent)`,
  },
});

export function ZoomControls({
  labels,
  media = false,
}: {
  labels: ImageViewportLabels;
  media?: boolean;
}) {
  const controls = useControls();
  const scale = useTransformComponent(({ state }) => state.scale);
  const { minScale, maxScale } = controls.instance.setup;
  const percentage = Math.round(scale * 100) + "%";
  const button = {
    size: media ? "lg" : "md",
    variant: "ghost",
    ...stylex.props(media && mediaButton.tray),
  } as const;

  return (
    <div {...stylex.props(styles.controls, typeStep.uiSm)}>
      <Tooltip.Button
        {...button}
        aria-label={labels.zoomOut}
        disabled={scale <= minScale}
        onClick={() => void controls.zoomOut(undefined, selectionDurationMs())}
        isIconOnly
      >
        <Icon glyph={ZoomOut} />
      </Tooltip.Button>
      <Tooltip.Button
        {...button}
        aria-label={percentage + ", " + labels.actualSize}
        hint={labels.actualSize}
        onClick={() => void controls.centerView(1, selectionDurationMs())}
        {...stylex.props(media && mediaButton.tray, styles.zoomReset)}
      >
        {percentage}
      </Tooltip.Button>
      <Tooltip.Button
        {...button}
        aria-label={labels.zoomIn}
        disabled={scale >= maxScale}
        onClick={() => void controls.zoomIn(undefined, selectionDurationMs())}
        isIconOnly
      >
        <Icon glyph={ZoomIn} />
      </Tooltip.Button>
      <Tooltip.Button
        {...button}
        aria-label={labels.fit}
        onClick={() =>
          void controls.fitToView({
            maxScale: 1,
            animationTime: selectionDurationMs(),
          })
        }
        isIconOnly
      >
        <Icon glyph={FitToView} />
      </Tooltip.Button>
    </div>
  );
}

// Keys inside the camera pan and zoom the image instead of moving between images.
export function isImageCameraTarget(target: EventTarget | null): boolean {
  return (
    target instanceof Element &&
    target.closest('[data-slot="image-camera"]') !== null
  );
}

export function ImageViewport({
  image,
  label,
  labels,
  navigation,
}: {
  image: ImageSource;
  label: string;
  labels: ImageViewportLabels;
  navigation?: ReactNode;
}) {
  const camera = useRef<ReactZoomPanPinchContentRef>(null);
  const viewportProps = {
    role: "region",
    "aria-label": label,
    "data-slot": "image-camera",
    "data-focus-inset": "",
  } as const;
  useLayoutEffect(() => {
    const controls = camera.current;
    if (!controls) return;
    const {
      wrapperComponent: port,
      contentComponent: content,
      setup,
    } = controls.instance;
    if (!port || !content) return;
    let previousFit: number | undefined;
    const resize = () => {
      if (
        !port.clientWidth ||
        !port.clientHeight ||
        !content.offsetWidth ||
        !content.offsetHeight
      )
        return;
      const fit = Math.max(
        setup.minScale,
        Math.min(
          1,
          port.clientWidth / content.offsetWidth,
          port.clientHeight / content.offsetHeight,
        ),
      );
      // Follow a fitted image through reflow, leaving a reader's own zoom alone.
      if (previousFit === undefined || controls.state.scale === previousFit)
        void controls.centerView(fit, 0);
      previousFit = fit;
    };
    const observer = new ResizeObserver(resize);
    observer.observe(port);
    observer.observe(content);
    resize();
    return () => observer.disconnect();
  }, [image.src, image.width, image.height]);
  return (
    <div {...stylex.props(styles.frame)}>
      <TransformWrapper
        ref={camera}
        minScale={0.01}
        maxScale={16}
        doubleClick={{ disabled: true }}
        keyboard={{ disabled: false, animationTime: 0 }}
      >
        <TransformComponent
          wrapperProps={viewportProps}
          wrapperStyle={{
            width: "100%",
            height: "100%",
            flex: 1,
            minHeight: 0,
          }}
          contentStyle={{ width: "max-content", height: "max-content" }}
        >
          <img
            key={image.src}
            src={image.src}
            alt={image.alt}
            title={image.title}
            width={image.width}
            height={image.height}
            draggable={false}
            {...stylex.props(styles.image)}
          />
        </TransformComponent>
        <div {...stylex.props(styles.tray)}>
          {navigation}
          <ZoomControls labels={labels} media />
        </div>
      </TransformWrapper>
    </div>
  );
}
