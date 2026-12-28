import type { Translate } from "@/lib/i18n/index";

export function imageGalleryLabels(t: Translate) {
  return {
    close: t("message.image.close"),
    description: t("message.image.description"),
    fit: t("message.image.fit"),
    actualSize: t("message.media.centerActualSize"),
    zoomIn: t("message.image.zoomIn"),
    zoomOut: t("message.image.zoomOut"),
    previous: t("message.image.previous"),
    next: t("message.image.next"),
  };
}
