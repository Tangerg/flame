import * as stylex from "@stylexjs/stylex";
import { useLayoutEffect, useRef, type ReactNode, type RefObject } from "react";
import {
  TransformComponent,
  TransformWrapper,
  useControls,
  useTransformComponent,
  type ReactZoomPanPinchContentRef,
} from "react-zoom-pan-pinch";
import { FitToView, ZoomIn, ZoomOut } from "@flame/icons/react";
import { selectionDurationMs } from "./selection-motion";
import { color, space, type as typeStep } from "./tokens.stylex";
import { Tooltip } from "./tooltip";
import { Icon } from "./font-scale";

/** The caller owns the source URL for as long as the image can be displayed. */
export interface ImageSource {
  readonly src: string;
  readonly alt: string;
  readonly title?: string;
  readonly width?: number;
  readonly height?: number;
}
/** Localized camera controls shared by image and figure viewers. */
export interface ImageViewportLabels {
  zoomIn: string;
  zoomOut: string;
  fit: string;
  actualSize: string;
}

const styles = stylex.create({
  pan: { cursor: { default: "grab", ":active": "grabbing" } },
  focus: {
    ":focus-visible:not([data-chrome-focus]):not([contenteditable])": {
      outline: "none",
      "::after": {
        content: "",
        position: "absolute",
        inset: 0,
        zIndex: 1,
        pointerEvents: "none",
        outline: "var(--focus-ring)",
        outlineOffset: "var(--focus-inset-offset)",
      },
    },
  },
  controls: {
    display: "flex",
    alignItems: "center",
    gap: space.s1,
  },
  zoomReset: {
    fontVariantNumeric: "tabular-nums",
    minWidth: space.s16,
  },
});
/** Shared control colors for buttons placed over media. */
export const mediaButton = stylex.create({
  tray: {
    "--button-fg": color.onMedia,
    "--button-bg-hover": `color-mix(in srgb, ${color.onMedia} 12%, transparent)`,
    "--button-bg-pressed": `color-mix(in srgb, ${color.onMedia} 16%, transparent)`,
  },
});

/** Camera actions for the enclosing transform. */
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

type SurfaceProps = {
  label: string;
  children: ReactNode;
} & (
  | { image: ImageSource; footer: ReactNode }
  | {
      hand: boolean;
      header: ReactNode;
      focusRef: RefObject<HTMLElement | null>;
    }
);

/** Provides a transform shared by the visible media and its controls. */
export function ZoomSurface(props: SurfaceProps) {
  const camera = useRef<ReactZoomPanPinchContentRef>(null);
  const image = "image" in props ? props.image : undefined;
  const focusRef = "focusRef" in props ? props.focusRef : undefined;
  const hand = "hand" in props && props.hand;
  const select = !image && !hand;
  const userSelect = select ? "text" : "none";
  const viewportProps = {
    role: "region",
    "aria-label": props.label,
    "aria-keyshortcuts": "ArrowUp ArrowDown ArrowLeft ArrowRight",
    "data-slot": image ? "image-camera" : "figure-camera",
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
    if (focusRef) focusRef.current = port;
    let previousFit: number | undefined;
    const resize = () => {
      if (
        !port.clientWidth ||
        !port.clientHeight ||
        !content.offsetWidth ||
        !content.offsetHeight
      ) {
        return;
      }
      const fit = Math.max(
        setup.minScale,
        Math.min(
          1,
          port.clientWidth / content.offsetWidth,
          port.clientHeight / content.offsetHeight,
        ),
      );
      if (previousFit === undefined || controls.state.scale === previousFit) {
        void controls.centerView(fit, 0);
      }
      previousFit = fit;
    };
    const observer = new ResizeObserver(resize);
    observer.observe(port);
    observer.observe(content);
    resize();
    return () => {
      observer.disconnect();
      if (focusRef) focusRef.current = null;
    };
  }, [image?.src, image?.width, image?.height, focusRef]);
  return (
    <TransformWrapper
      ref={camera}
      minScale={0.01}
      maxScale={16}
      doubleClick={{ disabled: true }}
      panning={{ activationKeys: select ? [" "] : [] }}
      keyboard={{
        disabled: false,
        animationTime: 0,
        excluded: ["text", "a", "button", "input", "textarea"],
      }}
    >
      {"header" in props && props.header}
      <TransformComponent
        wrapperProps={viewportProps}
        wrapperClass={stylex.props(styles.focus, hand && styles.pan).className}
        wrapperStyle={{ width: "100%", height: "100%", flex: 1, minHeight: 0 }}
        contentStyle={{
          width: "max-content",
          height: "max-content",
          WebkitUserSelect: userSelect,
          userSelect,
        }}
      >
        {props.children}
      </TransformComponent>
      {"footer" in props && props.footer}
    </TransformWrapper>
  );
}
