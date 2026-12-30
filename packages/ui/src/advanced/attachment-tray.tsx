import { X } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { AnimatePresence, motion as animate, useIsPresent } from "motion/react";
import { useRef, type ReactNode } from "react";
import { AttachmentImage } from "../basic/attachment-image";
import { ButtonPrimitive } from "../basic/button-primitive";
import { Icon } from "../basic/font-scale";
import {
  ImageGallery,
  useImageSelection,
  type GalleryImage,
  type GalleryLabels,
} from "./image-preview";
import type { ImageSource } from "../image-view";
import { ScrollShadow } from "../basic/scroll-shadow";
import { selectionTransition } from "../selection-motion";
import { Spinner } from "../basic/spinner";
import {
  color,
  corner,
  motion,
  radius,
  space,
  surface,
} from "../tokens.stylex";
import { Tooltip } from "../basic/tooltip";

const REVEALED = ":is(:hover, :has(:focus-visible))";
const styles = stylex.create({
  tray: {
    display: "flex",
    flexDirection: "column",
    gap: space.s2,
    minWidth: 0,
    maxWidth: "100%",
  },
  fold: {
    cursor: "auto",
    display: "grid",
    flexShrink: 0,
    gridTemplateRows: "minmax(0, 0fr)",
    transitionProperty: "grid-template-rows",
    transitionDuration: motion.fast,
    transitionTimingFunction: motion.easeOut,
  },
  open: { gridTemplateRows: "minmax(0, 1fr)" },
  clip: {
    minHeight: 0,
    minWidth: 0,
    overflow: "clip",
    overflowClipMargin: space.s1,
  },
  scroll: {
    maxHeight: "calc(var(--spacing) * 44)",
    overflowY: "auto",
    overscrollBehavior: "contain",
    marginBlockStart: "calc(var(--spacing) * -1)",
    marginInline: "calc(var(--spacing) * -1)",
    maxWidth: "none",
    paddingBlockStart: space.s1,
    paddingInline: space.s1,
    paddingBlockEnd: space.s2,
  },
  row: {
    display: { default: "flex", ":empty": "none" },
    flexWrap: "wrap",
    gap: space.s1_5,
    minWidth: 0,
  },
  end: { justifyContent: "flex-end" },
  part: { display: "flex", minWidth: 0, maxWidth: "100%" },
  tile: {
    position: "relative",
    display: "grid",
    placeItems: "center",
    inlineSize: space.s14,
    blockSize: space.s14,
    maxInlineSize: "100%",
    borderRadius: `var(--composer-attachment-radius, ${radius.sm})`,
    backgroundColor: surface.surfaceSecondary,
    outline: { "@media (forced-colors: active)": "1px solid CanvasText" },
    "--attachment-opacity": { default: "0", [REVEALED]: "1" },
    "--attachment-events": { default: "none", [REVEALED]: "auto" },
  },
  remove: {
    position: "absolute",
    insetBlockStart: space.s1,
    insetInlineEnd: space.s1,
    display: "grid",
    placeItems: "center",
    width: `max(${space.s5}, var(--control-target-min))`,
    height: `max(${space.s5}, var(--control-target-min))`,
    borderWidth: 0,
    padding: 0,
    backgroundColor: surface.mediaScrim,
    color: color.onMedia,
    opacity: {
      default: "var(--attachment-opacity)",
      "@media (hover: none)": 1,
    },
    pointerEvents: {
      default: "var(--attachment-events)",
      "@media (hover: none)": "auto",
    },
    transitionProperty: "opacity",
    transitionDuration: motion.fast,
    transitionTimingFunction: motion.easeState,
  },
});

interface Part {
  id: string;
  announcement?: string;
}
interface Slot extends Part {
  content: ReactNode;
  picture?: boolean;
}
interface Picture extends Part {
  image: ImageSource | undefined;
  label: string;
  remove?: { label: string; onClick(): void };
}
export type AttachmentEntry = Slot | Picture;
type TrayProps = { draft?: boolean; align?: "end" } & (
  | { items: readonly Slot[]; labels?: never }
  | { items: readonly AttachmentEntry[]; labels: GalleryLabels }
);

function DraftPart({ children }: { children: ReactNode }) {
  const present = useIsPresent();
  return (
    <animate.div
      {...stylex.props(styles.part)}
      inert={!present}
      initial={{ opacity: 0, scale: 0.92 }}
      animate={{ opacity: 1, scale: 1 }}
      exit={{ opacity: 0, scale: 0.92 }}
      transition={selectionTransition}
    >
      {children}
    </animate.div>
  );
}

function PictureTile({
  part,
  onOpen,
}: {
  part: Picture;
  onOpen(trigger: HTMLElement): void;
}) {
  const { image, label, remove } = part;
  return (
    <div {...stylex.props(styles.tile)}>
      {image ? (
        <AttachmentImage
          image={image}
          size="tile"
          aria-label={label}
          aria-haspopup="dialog"
          data-focus-inset=""
          onClick={(event) => onOpen(event.currentTarget)}
        />
      ) : (
        <span role="img" aria-label={label} {...stylex.props(styles.part)}>
          <Spinner size="sm" />
        </span>
      )}
      {remove && (
        <Tooltip>
          <ButtonPrimitive
            aria-label={remove.label}
            onClick={remove.onClick}
            {...stylex.props(styles.remove, corner.pill)}
          >
            <Icon glyph={X} size="xs" />
          </ButtonPrimitive>
          <Tooltip.Content>{remove.label}</Tooltip.Content>
        </Tooltip>
      )}
    </div>
  );
}

export function AttachmentTray({ items, labels, draft, align }: TrayProps) {
  const pictures: AttachmentEntry[] = [];
  const files: Slot[] = [];
  const ready: GalleryImage[] = [];
  for (const item of items) {
    if ("image" in item) {
      pictures.push(item);
      if (item.image) ready.push({ ...item.image, id: item.id });
    } else if (item.picture) pictures.push(item);
    else files.push(item);
  }
  const { show, gallery } = useImageSelection(ready, labels);
  const scroller = useRef<HTMLDivElement>(null);

  function row(entries: AttachmentEntry[]) {
    const parts = entries.map((item) => {
      const content =
        "content" in item ? (
          item.content
        ) : (
          <PictureTile
            part={item}
            onOpen={(trigger) => show(item.id, trigger)}
          />
        );
      return draft ? (
        <DraftPart key={item.id}>{content}</DraftPart>
      ) : (
        <div key={item.id} {...stylex.props(styles.part)}>
          {content}
        </div>
      );
    });
    return (
      <div {...stylex.props(styles.row, align === "end" && styles.end)}>
        {draft ? (
          <AnimatePresence initial={false}>{parts}</AnimatePresence>
        ) : (
          parts
        )}
      </div>
    );
  }
  const rows = (
    <>
      {row(pictures)}
      {row(files)}
    </>
  );
  return (
    <>
      {draft ? (
        <>
          <span role="status" aria-atomic="false" className="sr-only">
            {items.map(
              (item) =>
                item.announcement && (
                  <span key={item.id}>{item.announcement}</span>
                ),
            )}
          </span>
          <div
            data-slot="draft-attachments"
            data-occupied={items.length ? "" : undefined}
            {...stylex.props(styles.fold, items.length > 0 && styles.open)}
          >
            <div {...stylex.props(styles.clip)}>
              <ScrollShadow
                ref={scroller}
                size={24}
                {...stylex.props(styles.tray, styles.scroll)}
              >
                {rows}
              </ScrollShadow>
            </div>
          </div>
        </>
      ) : (
        <div {...stylex.props(styles.tray)}>{rows}</div>
      )}
      {labels && <ImageGallery labels={labels} {...gallery} />}
    </>
  );
}
