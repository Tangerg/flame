import * as stylex from "@stylexjs/stylex";
import {
  useImperativeHandle,
  useLayoutEffect,
  useRef,
  type ReactNode,
  type Ref,
} from "react";
import {
  TransformComponent,
  TransformWrapper,
  useControls,
  useTransformComponent,
  type ReactZoomPanPinchContentRef,
} from "react-zoom-pan-pinch";
import { FitToView, ZoomIn, ZoomOut } from "@flame/icons/react";
import { themeMs } from "../theme-motion";
import { space, type as typeStep } from "../tokens.stylex";
import { vocab } from "../vocabulary";
import { Tooltip } from "../basic/tooltip";
import { Icon } from "../basic/font-scale";
import type { ImageSource, ImageViewportLabels } from "../image-view";

const styles = stylex.create({
  pan: { cursor: { default: "grab", ":active": "grabbing" } },
  focus: {
    ":focus-visible": {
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
  zoomReset: { minWidth: space.s16 },
});

export function ZoomControls({ labels }: { labels: ImageViewportLabels }) {
  const controls = useControls();
  const scale = useTransformComponent(({ state }) => state.scale);
  const { minScale, maxScale } = controls.instance.setup;
  const percentage = Math.round(scale * 100) + "%";

  return (
    <div {...stylex.props(styles.controls, typeStep.uiSm)}>
      <Tooltip.Button
        variant="ghost"
        aria-label={labels.zoomOut}
        disabled={scale <= minScale}
        onClick={() => void controls.zoomOut(undefined, themeMs("slow"))}
        isIconOnly
      >
        <Icon glyph={ZoomOut} />
      </Tooltip.Button>
      <Tooltip.Button
        variant="ghost"
        aria-label={percentage + ", " + labels.actualSize}
        hint={labels.actualSize}
        onClick={() => void controls.centerView(1, themeMs("slow"))}
        {...stylex.props(styles.zoomReset)}
      >
        <span {...stylex.props(vocab.figures)}>{percentage}</span>
      </Tooltip.Button>
      <Tooltip.Button
        variant="ghost"
        aria-label={labels.zoomIn}
        disabled={scale >= maxScale}
        onClick={() => void controls.zoomIn(undefined, themeMs("slow"))}
        isIconOnly
      >
        <Icon glyph={ZoomIn} />
      </Tooltip.Button>
      <Tooltip.Button
        variant="ghost"
        aria-label={labels.fit}
        onClick={() =>
          void controls.fitToView({
            maxScale: 1,
            animationTime: themeMs("slow"),
          })
        }
        isIconOnly
      >
        <Icon glyph={FitToView} />
      </Tooltip.Button>
    </div>
  );
}

/**
 * Whether an event comes from a surface, whose keys move and zoom what it
 * shows.
 */
export function isZoomTarget(target: EventTarget | null): boolean {
  return (
    target instanceof Element &&
    target.closest('[data-slot="zoom-surface"]') !== null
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
      focusRef: Ref<HTMLElement>;
    }
);

export function ZoomSurface(props: SurfaceProps) {
  const camera = useRef<ReactZoomPanPinchContentRef>(null);
  const image = "image" in props ? props.image : undefined;
  const hand = "hand" in props && props.hand;
  const select = !image && !hand;
  const userSelect = select ? "text" : "none";
  const viewportProps = {
    role: "region",
    "aria-label": props.label,
    "aria-keyshortcuts": "ArrowUp ArrowDown ArrowLeft ArrowRight",
    "data-slot": "zoom-surface",
    "data-focus-inset": "",
  } as const;
  useImperativeHandle(
    "focusRef" in props ? props.focusRef : undefined,
    () => camera.current!.instance.wrapperComponent!,
    [],
  );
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
    return () => observer.disconnect();
  }, [image?.src, image?.width, image?.height]);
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
