import { useState, type ComponentProps, type MouseEventHandler, type ReactElement } from "react";
import { Download } from "@flame/icons/react";
import { ImageGallery, type ImageSource } from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import { useCommandAction } from "@/features/command/public/commandAction";
import { useMessageSave } from "@/features/chat/public/messageSave";
import { MESSAGE_CONTENT_SELECTOR } from "@/features/chat/message/ui/messageContent";

const PREVIEW_TRIGGER_ATTR = "data-message-image-preview-trigger";

interface DownloadFailure {
  index: number;
  message: string;
}

// `items` is created once per opening, so its identity names one gallery lifetime.
interface GalleryState {
  items: ImageSource[];
  index: number;
  downloadFailure?: DownloadFailure;
}

interface TriggerProps {
  "data-message-image-preview-trigger": "true";
  onClick: MouseEventHandler<HTMLButtonElement>;
}

interface Props extends Pick<ComponentProps<typeof ImageGallery>, "renderEntry" | "finalFocus"> {
  item?: ImageSource;
  trigger: (props: TriggerProps) => ReactElement;
}

function numericAttribute(image: HTMLImageElement, name: "width" | "height") {
  const value = image.getAttribute(name);
  if (!value) return undefined;
  const parsed = Number(value);
  return Number.isFinite(parsed) && parsed > 0 ? parsed : undefined;
}

function galleryRoot(trigger: HTMLButtonElement) {
  return trigger.closest(MESSAGE_CONTENT_SELECTOR) ?? trigger.closest(".md");
}

function collectGallery(trigger: HTMLButtonElement, fallback: ImageSource): GalleryState {
  const root = galleryRoot(trigger);
  if (!root) return { items: [fallback], index: 0 };

  const messageRoot = root.matches(MESSAGE_CONTENT_SELECTOR) ? root : null;
  const markdownRoot = messageRoot ? null : root;
  const triggers = Array.from(
    root.querySelectorAll<HTMLButtonElement>(`button[${PREVIEW_TRIGGER_ATTR}="true"]`),
  ).filter((candidate) =>
    messageRoot
      ? candidate.closest(MESSAGE_CONTENT_SELECTOR) === messageRoot
      : candidate.closest(".md") === markdownRoot,
  );

  const items: ImageSource[] = [];
  let index = 0;
  for (const candidate of triggers) {
    const image = candidate.querySelector<HTMLImageElement>("img");
    const src = image?.currentSrc || image?.getAttribute("src") || "";
    if (!image || !src) continue;
    if (candidate === trigger) index = items.length;
    items.push({
      src,
      alt: image.alt,
      title: image.title || undefined,
      width: numericAttribute(image, "width"),
      height: numericAttribute(image, "height"),
    });
  }
  return items.length > 0 ? { items, index } : { items: [fallback], index: 0 };
}

export function ImagePreviewGallery({ item, trigger, renderEntry, finalFocus }: Props) {
  const { image: saveInlineImage } = useMessageSave();
  const t = useT();
  const [gallery, setGallery] = useState<GalleryState | null>(null);
  const active = gallery?.items[gallery.index] ?? item;
  const activeLabel = active?.alt || active?.title || t("message.image.previewTitle");
  const failure = gallery?.downloadFailure;

  const save = useCommandAction({
    fallback: t("message.image.downloadFailed"),
    // `run` keeps the sink from the render that started it, so a late failure names that
    // gallery and image and is dropped once that gallery has closed or been replaced.
    onError: (message) => {
      if (!gallery) return;
      const { items, index } = gallery;
      setGallery((current) =>
        current && current.items === items
          ? { ...current, downloadFailure: { index, message } }
          : current,
      );
    },
  });
  const download = () => {
    if (!active) return;
    save.run(() => {
      setGallery((current) => current && { ...current, downloadFailure: undefined });
      return saveInlineImage(active.src);
    });
  };
  const select = (index: number) => {
    setGallery((current) => current && { ...current, index });
  };
  function describeFailure({ index, message }: DownloadFailure) {
    const name = t("message.image.numbered", { index: index + 1 });
    return {
      title: name,
      message,
      action:
        index === gallery?.index
          ? { label: t("common.retry"), onClick: download }
          : { label: t("message.image.view", { name }), onClick: () => select(index) },
    };
  }

  return (
    <ImageGallery
      open={gallery !== null}
      onOpenChange={(open) => {
        if (!open) setGallery(null);
      }}
      finalFocus={finalFocus}
      renderEntry={renderEntry}
      trigger={
        item &&
        trigger({
          "data-message-image-preview-trigger": "true",
          onClick: (event) => setGallery(collectGallery(event.currentTarget, item)),
        })
      }
      image={active}
      label={activeLabel}
      labels={{
        close: t("message.image.close"),
        description: t("message.image.description"),
        fit: t("message.image.fit"),
        actualSize: t("message.media.centerActualSize"),
        zoomIn: t("message.image.zoomIn"),
        zoomOut: t("message.image.zoomOut"),
      }}
      navigation={
        gallery
          ? {
              index: gallery.index,
              count: gallery.items.length,
              onIndexChange: select,
              previousLabel: t("message.image.previous"),
              nextLabel: t("message.image.next"),
            }
          : undefined
      }
      action={{
        icon: Download,
        label: t("message.image.download"),
        isPending: save.busy,
        onClick: download,
        failure: failure && describeFailure(failure),
      }}
    />
  );
}
