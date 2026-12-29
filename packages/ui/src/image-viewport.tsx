import * as stylex from "@stylexjs/stylex";
import type { ReactNode } from "react";
import { color, radius, space, surface } from "./tokens.stylex";
import { ZoomControls, ZoomSurface } from "./zoom-surface";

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
});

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
  return (
    <div {...stylex.props(styles.frame)}>
      <ZoomSurface
        image={image}
        label={label}
        footer={
          <div {...stylex.props(styles.tray)}>
            {navigation}
            <ZoomControls labels={labels} media />
          </div>
        }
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
      </ZoomSurface>
    </div>
  );
}
