import * as stylex from "@stylexjs/stylex";
import { useLayoutEffect, useRef } from "react";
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
  actualSize?: string;
}
const styles = stylex.create({
  frame: {
    position: "relative",
    display: "flex",
    flexDirection: "column",
    flex: 1,
    minWidth: 0,
    minHeight: 0,
  },
  port: {
    minHeight: 0,
    flex: 1,
    overflow: "hidden",
    width: "100%",
    height: "100%",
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
    borderRadius: `calc(${radius.button} + ${space.s1})`,
    position: "absolute",
    bottom: space.s3,
    left: "50%",
    zIndex: 1,
    translate: "-50% 0",
    backgroundColor: surface.mediaScrim,
    padding: space.s1,
    color: color.onMedia,
  },
  zoomReset: {
    fontVariantNumeric: "tabular-nums",
    minWidth: space.s16,
  },
});
// Media sits on a dark field in either theme, so a button over it keeps light ink; `scrim`
// gives a button floating directly on the image its own backing.
export const mediaButton = stylex.create({
  tray: {
    "--button-fg": color.onMedia,
    "--button-bg-hover": `color-mix(in srgb, ${color.onMedia} 12%, transparent)`,
    "--button-bg-pressed": `color-mix(in srgb, ${color.onMedia} 16%, transparent)`,
  },
  scrim: {
    "--button-bg": surface.mediaScrim,
    "--button-fg": color.onMedia,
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
    <div
      {...stylex.props(styles.controls, media && styles.tray, typeStep.uiSm)}
    >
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
        aria-label={
          labels.actualSize ? percentage + ", " + labels.actualSize : percentage
        }
        hint={labels.actualSize ?? "100%"}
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
}: {
  image: ImageSource;
  label: string;
  labels: ImageViewportLabels;
}) {
  const camera = useRef<ReactZoomPanPinchContentRef>(null);
  const imageElement = useRef<HTMLImageElement>(null);
  const viewportProps = {
    role: "region",
    "aria-label": label,
    "data-slot": "image-camera",
  } as const;
  useLayoutEffect(() => {
    if (imageElement.current?.complete)
      void camera.current?.fitToView({ maxScale: 1, animationTime: 0 });
  }, [image]);
  return (
    <div {...stylex.props(styles.frame)}>
      <TransformWrapper
        ref={camera}
        minScale={0.01}
        maxScale={16}
        doubleClick={{ disabled: true }}
        keyboard={{ disabled: false, animationTime: 0 }}
        onInit={(controls) => {
          void controls.fitToView({ maxScale: 1, animationTime: 0 });
        }}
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
            ref={imageElement}
            src={image.src}
            alt={image.alt}
            title={image.title}
            width={image.width}
            height={image.height}
            draggable={false}
            onLoad={(event) => {
              if (event.currentTarget === imageElement.current)
                void camera.current?.fitToView({
                  maxScale: 1,
                  animationTime: 0,
                });
            }}
            {...stylex.props(styles.image)}
          />
        </TransformComponent>
        <ZoomControls labels={labels} media />
      </TransformWrapper>
    </div>
  );
}
