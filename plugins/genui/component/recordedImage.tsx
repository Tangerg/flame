import { useEffect, useState } from "react";
import {
  RpcError,
  RpcTransportError,
  OperationFailure,
} from "@flame/runtime-client";
import {
  EvidenceImage,
  Skeleton,
  ImageNotice,
  Metadata,
  type PixelSize,
} from "@flame/ui";
import type { imageReader } from "./imageReader";
import { useDisplay } from "./display";

type Preview = PixelSize & { url: string };

function ImagePlaceholder({ alt }: { alt: string }) {
  const { t } = useDisplay();
  return (
    <div aria-busy="true">
      <Skeleton style={{ width: "100%", height: "clamp(5rem, 24vh, 14rem)" }} />
      <Metadata>
        {alt} · {t("image.loading")}
      </Metadata>
    </div>
  );
}

function PreviewImage({
  source,
  alt,
  read,
}: {
  source: string;
  alt: string;
  read: ReturnType<typeof imageReader>;
}) {
  const { t } = useDisplay();
  const [image, setImage] = useState<Preview | null>();
  const [error, setError] = useState<unknown>();
  useEffect(() => {
    const lifetime = new AbortController();
    let url: string | undefined;
    async function load() {
      const result = await read(source, lifetime.signal);
      if (lifetime.signal.aborted) return;
      if (!result) {
        setImage(null);
        return;
      }
      url = URL.createObjectURL(result.blob);
      setImage({ url, width: result.width, height: result.height });
    }
    setImage(undefined);
    void load().catch((cause: unknown) => {
      if (lifetime.signal.aborted) return;
      if (
        cause instanceof RpcError ||
        cause instanceof RpcTransportError ||
        cause instanceof OperationFailure ||
        cause instanceof SyntaxError
      ) {
        setImage(null);
      } else setError(() => cause);
    });
    return () => {
      lifetime.abort();
      if (url) URL.revokeObjectURL(url);
    };
  }, [read, source]);
  if (error) throw error;
  if (image === undefined) return <ImagePlaceholder alt={alt} />;
  if (!image)
    return <ImageNotice label={alt} detail={t("image.unavailable")} />;
  return (
    <span onErrorCapture={() => setImage(null)}>
      <EvidenceImage
        src={image.url}
        alt={alt}
        width={image.width}
        height={image.height}
        loading="lazy"
        decoding="async"
        labels={{
          view: t("image.view"),
          description: alt,
          close: t("dialog.close"),
          zoomIn: t("image.zoomIn"),
          zoomOut: t("image.zoomOut"),
          fit: t("image.fit"),
        }}
      />
    </span>
  );
}

export function RecordedImage({
  source,
  description,
}: {
  source: string;
  description: string;
}) {
  const { images, t } = useDisplay();
  const alt = typeof description === "string" ? description : "";
  if (typeof source !== "string" || images === "unavailable")
    return <ImageNotice label={alt} detail={t("image.unavailable")} />;
  if (images === "loading") return <ImagePlaceholder alt={alt} />;
  return <PreviewImage key={source} source={source} alt={alt} read={images} />;
}
