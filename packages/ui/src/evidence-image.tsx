import * as stylex from "@stylexjs/stylex";
import { ButtonPrimitive } from "./button-primitive";
import type { ImageSource } from "./zoom-surface";
import { ImagePreview, type ImagePreviewLabels } from "./image-preview";

/** Preview controls and the accessible action label used when no alternative text is available. */
export interface EvidenceImageLabels extends ImagePreviewLabels {
  view: string;
}

const styles = stylex.create({
  trigger: {
    display: "inline-flex",
    minWidth: "var(--control-target-min)",
    minHeight: "var(--control-target-min)",
    maxWidth: "100%",
    alignItems: "center",
    justifyContent: "center",
    padding: 0,
    borderWidth: 0,
    borderRadius: 0,
    backgroundColor: "transparent",
    verticalAlign: "middle",
    cursor: "zoom-in",
  },
  image: {
    display: "block",
    width: "auto",
    height: "auto",
    maxWidth: "100%",
    maxHeight: "20rem",
    objectFit: "contain",
    outline: "1px solid var(--color-media-edge)",
    outlineOffset: "-1px",
  },
});

type EvidenceImageProps = Pick<
  ImageSource,
  "src" | "alt" | "width" | "height"
> & {
  labels: EvidenceImageLabels;
  loading?: "eager" | "lazy";
  decoding?: "async" | "sync" | "auto";
  onLoad?(): void;
  onError?(): void;
};

/** Opens the source shown in the evidence, resetting the preview when the source changes. */
export function EvidenceImage({
  src,
  alt,
  labels,
  width,
  height,
  loading,
  decoding,
  onLoad,
  onError,
}: EvidenceImageProps) {
  const label = alt || labels.view;
  return (
    <ImagePreview
      key={src}
      src={src}
      alt={alt}
      width={width}
      height={height}
      label={label}
      labels={labels}
      trigger={
        <ButtonPrimitive
          aria-label={alt ? `${labels.view}: ${alt}` : labels.view}
          data-focus-outset=""
          {...stylex.props(styles.trigger)}
        >
          <img
            src={src}
            alt={alt}
            width={width}
            height={height}
            loading={loading}
            decoding={decoding}
            onLoad={onLoad}
            onError={onError}
            {...stylex.props(styles.image)}
          />
        </ButtonPrimitive>
      }
    />
  );
}
