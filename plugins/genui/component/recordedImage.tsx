import { imageLabels } from "@flame/component-sdk";
import { AsyncImage, ImageNotice, useAsyncImage } from "@flame/ui";
import { useDisplay } from "./display";

export function RecordedImage({
  source,
  description,
}: {
  source: string;
  description: string;
}) {
  const { images, t } = useDisplay();
  const alt = typeof description === "string" ? description : "";
  const image = useAsyncImage(
    typeof source === "string" ? source : undefined,
    typeof images === "function" ? images : undefined,
  );
  const unavailable = t("image.unavailable");
  if (typeof source !== "string" || images === "unavailable") {
    return <ImageNotice label={alt} detail={unavailable} />;
  }
  return (
    <AsyncImage
      image={image}
      alt={alt}
      loading="lazy"
      labels={{ ...imageLabels(t), loading: t("image.loading"), unavailable }}
    />
  );
}
