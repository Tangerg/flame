import { Download } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { useRef, useState } from "react";
import { Button } from "../basic/button";
import { ButtonPrimitive } from "../basic/button-primitive";
import { controlStyles } from "../control.styles";
import { Icon } from "../basic/font-scale";
import {
  ImageGallery,
  useImageSelection,
  type GalleryImage,
  type GalleryLabels,
} from "./image-preview";
import { Notice } from "../basic/notice";
import { Tile, TileGrid } from "../basic/records";
import { layout, radius } from "../tokens.stylex";

const styles = stylex.create({
  grid: {
    display: "grid",
    gridTemplateColumns: "minmax(0, 1fr)",
    minWidth: 0,
    maxWidth: "42rem",
    gap: layout.contentGap,
  },
  trigger: {
    width: "100%",
    maxWidth: "11rem",
    borderRadius: radius.lg,
    cursor: "zoom-in",
  },
  thumbnail: {
    display: "block",
    width: "100%",
    aspectRatio: "1",
    objectFit: "contain",
  },
});

export interface ImageGridProps {
  label: string;
  images: readonly GalleryImage[];
  labels: GalleryLabels & { preview(name: string): string };
  download?: {
    format: string;
    label(name: string): string;
    save(image: GalleryImage): Promise<void>;
    failure(name: string, error: unknown): { title: string; message: string };
    retryLabel: string;
  };
}

type DownloadState =
  | { id: string; pending: true }
  | { id: string; pending: false; error: unknown };

export function ImageGrid({ label, images, labels, download }: ImageGridProps) {
  const { show, gallery } = useImageSelection(images, labels);
  const [state, setState] = useState<DownloadState>();
  const retryTarget = useRef<HTMLButtonElement>(null);
  const failed =
    state?.pending === false && images.find((image) => image.id === state.id);
  const failure = failed &&
    download && {
      ...download.failure(failed.alt, state.error),
      action: { label: download.retryLabel, onClick: () => void save(failed) },
    };

  async function save(image: GalleryImage) {
    if (!download || state?.pending) return;
    setState({ id: image.id, pending: true });
    try {
      await download.save(image);
      setState(undefined);
    } catch (error) {
      setState({ id: image.id, pending: false, error });
    }
  }

  function command(image: GalleryImage) {
    return {
      disabled: state?.pending && state.id !== image.id,
      isPending: state?.pending && state.id === image.id,
      onClick: () => void save(image),
    };
  }

  if (!images.length) return null;
  const active = gallery.image;
  return (
    <div {...stylex.props(styles.grid)}>
      {failure && !active && (
        <Notice
          status="danger"
          title={failure.title}
          action={{ ...failure.action, finalFocus: retryTarget }}
        >
          {failure.message}
        </Notice>
      )}
      <TileGrid aria-label={label} fit={{ minWidth: "7rem" }}>
        {images.map((image) => (
          <Tile
            key={image.id}
            unframed
            visual={
              <ButtonPrimitive
                aria-haspopup="dialog"
                aria-label={labels.preview(image.alt)}
                onClick={(event) => show(image.id, event.currentTarget)}
                {...stylex.props(styles.trigger, controlStyles.ringOutside)}
              >
                <img
                  src={image.src}
                  alt=""
                  {...stylex.props(styles.thumbnail)}
                />
              </ButtonPrimitive>
            }
          >
            <strong>{image.alt}</strong>
            {download && (
              <Button
                {...command(image)}
                ref={failed === image ? retryTarget : undefined}
                aria-label={download.label(image.alt)}
                variant="tertiary"
                size="sm"
              >
                <Icon glyph={Download} />
                {download.format}
              </Button>
            )}
          </Tile>
        ))}
      </TileGrid>
      <ImageGallery
        {...gallery}
        labels={labels}
        action={
          active &&
          download && {
            ...command(active),
            icon: Download,
            label: download.label(active.alt),
            failure: failed === active && failure ? failure : undefined,
          }
        }
      />
    </div>
  );
}
