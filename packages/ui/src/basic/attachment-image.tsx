import * as stylex from "@stylexjs/stylex";
import { ButtonPrimitive, type ButtonPrimitiveProps } from "./button-primitive";
import type { ImageSource } from "../image-view";
import { radius, space } from "../tokens.stylex";
import { vocab } from "../vocabulary";

const styles = stylex.create({
  frame: {
    display: "block",
    maxInlineSize: "100%",
    cursor: "zoom-in",
    overflow: "hidden",
    borderRadius: radius.card,
    borderWidth: 0,
    backgroundColor: "transparent",
    padding: 0,
  },
  // A percentage would not count in the width its surroundings take from it.
  smallFrame: { maxInlineSize: "calc(var(--spacing) * 60)" },
  tileFrame: { borderRadius: radius.sm },
  image: {
    display: "block",
    inlineSize: "auto",
    blockSize: "auto",
    maxBlockSize: "calc(var(--spacing) * 64)",
    maxInlineSize: "100%",
    borderRadius: "inherit",
    objectFit: "contain",
  },
  smallImage: { maxBlockSize: "calc(var(--spacing) * 36)" },
  tileImage: {
    inlineSize: space.s14,
    blockSize: space.s14,
    objectFit: "cover",
  },
});

export function AttachmentImage({
  image,
  size,
  onImageError,
  ...button
}: Omit<ButtonPrimitiveProps, "children" | "render" | "className" | "style"> & {
  image: ImageSource;
  size?: "small" | "tile";
  onImageError?(): void;
}) {
  return (
    <ButtonPrimitive
      {...button}
      {...stylex.props(
        styles.frame,
        size === "small" && styles.smallFrame,
        size === "tile" && styles.tileFrame,
      )}
    >
      <img
        src={image.src}
        alt={image.alt}
        title={image.title}
        width={image.width}
        height={image.height}
        decoding="async"
        onError={onImageError}
        {...stylex.props(
          vocab.mediaEdge,
          styles.image,
          size === "small" && styles.smallImage,
          size === "tile" && styles.tileImage,
        )}
      />
    </ButtonPrimitive>
  );
}
