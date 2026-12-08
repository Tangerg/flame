import * as stylex from "@stylexjs/stylex";
import { useMemo, useState, type ReactElement } from "react";
import { X } from "@flame/icons/react";
import {
  ImageViewport,
  mediaButton,
  type ImageSource,
  type ImageViewportLabels,
} from "./image-viewport";
import { LightboxDialog } from "./lightbox-dialog";
import { ScrollRegion } from "./scroll-region";
import { color, space, type } from "./tokens.stylex";
import { Button } from "./button";
import { Tooltip } from "./tooltip";
import { Icon } from "./font-scale";

export interface ImagePreviewLabels extends ImageViewportLabels {
  close: string;
  description: string;
}

const styles = stylex.create({
  frame: {
    display: "flex",
    width: "100%",
    height: "100%",
    minWidth: 0,
    minHeight: 0,
    flexDirection: "column",
  },
  header: {
    display: "flex",
    alignItems: "flex-start",
    flexShrink: 0,
    minWidth: 0,
    gap: space.s2,
    paddingBlockStart: space.s3,
    paddingInlineStart: `max(${space.s3}, var(--window-controls-gutter, 0px))`,
    paddingInlineEnd: space.s3,
    color: color.onMedia,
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
});

type ImagePreviewProps = Pick<
  ImageSource,
  "src" | "alt" | "width" | "height"
> & {
  label: string;
  labels: ImagePreviewLabels;
  trigger: ReactElement;
};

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
  const image = useMemo(
    () => ({ src, alt, width, height }),
    [src, alt, width, height],
  );
  return (
    <LightboxDialog
      open={open}
      onOpenChange={setOpen}
      kind="media"
      title={label}
      trigger={trigger}
    >
      <div {...stylex.props(styles.frame)}>
        <header {...stylex.props(styles.header)}>
          <ScrollRegion
            as="span"
            label={labels.description}
            styles={[styles.identity, type.uiSm]}
          >
            {label}
          </ScrollRegion>
          <Tooltip>
            <Button
              aria-label={labels.close}
              onClick={() => setOpen(false)}
              variant="ghost"
              isIconOnly
              size="lg"
              {...stylex.props(mediaButton.tray)}
            >
              <Icon glyph={X} size="md" />
            </Button>
            <Tooltip.Content>{labels.close}</Tooltip.Content>
          </Tooltip>
        </header>
        <ImageViewport image={image} label={label} labels={labels} />
      </div>
    </LightboxDialog>
  );
}
