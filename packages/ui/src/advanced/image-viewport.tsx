import * as stylex from "@stylexjs/stylex";
import type { ReactNode } from "react";
import { MEDIA_SURFACE } from "../control-surface";
import { radius, space } from "../tokens.stylex";
import type { ImageSource, ImageViewportLabels } from "../image-view";
import { ZoomControls, ZoomSurface } from "./zoom-surface";

const styles = stylex.create({
  frame: {
    display: "flex",
    flexDirection: "column",
    flex: 1,
    minWidth: 0,
    minHeight: 0,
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
  },
});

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
    <div {...stylex.props(MEDIA_SURFACE.field, styles.frame)}>
      <ZoomSurface
        image={image}
        label={label}
        footer={
          <div {...stylex.props(styles.tray)}>
            {navigation}
            <ZoomControls labels={labels} />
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
