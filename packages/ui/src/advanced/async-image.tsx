import * as stylex from "@stylexjs/stylex";
import { useEffect, useMemo, useRef, useState } from "react";
import { Disclosure } from "../basic/disclosure";
import { EvidenceImage, type EvidenceImageLabels } from "./evidence-image";
import type { PixelSize } from "./image-dimensions";
import { ImageNotice } from "../basic/image-notice";
import { Notice } from "../basic/notice";
import { RecordBody, RecordGroup } from "../basic/records";
import { Skeleton, SkeletonGroup } from "../basic/skeleton";

const styles = stylex.create({
  placeholder: {
    width: "100%",
    height: "clamp(5rem, 24vh, 14rem)",
  },
});

type Result =
  | ({ kind: "image"; url: string; ready: boolean } & Partial<PixelSize>)
  | { kind: "failed"; error: unknown }
  | { kind: "unavailable" };

export type ImageLoader<T> = (
  source: T,
  signal: AbortSignal,
) => Promise<({ blob: Blob } & Partial<PixelSize>) | undefined>;

export function useAsyncImage<T>(
  source: T | undefined,
  read: ImageLoader<T> | undefined,
  signal?: AbortSignal,
) {
  const [attempt, setAttempt] = useState(0);
  const request = useMemo(
    () => ({ source, read, signal, attempt }),
    [source, read, signal, attempt],
  );
  const [result, setResult] = useState<{
    request: typeof request;
    value: Result;
    release?(): void;
  }>();
  useEffect(() => {
    const { read, source, signal } = request;
    if (!read || source === undefined || signal?.aborted) return;
    const controller = new AbortController();
    const lifetime = signal
      ? AbortSignal.any([signal, controller.signal])
      : controller.signal;
    let url: string | undefined;
    function release() {
      if (!url) return;
      URL.revokeObjectURL(url);
      url = undefined;
    }
    lifetime.addEventListener(
      "abort",
      () => {
        release();
        if (!controller.signal.aborted) setResult(undefined);
      },
      { once: true },
    );
    const load = async () => {
      try {
        const image = await read(source, lifetime);
        if (lifetime.aborted) return;
        if (!image) {
          setResult({ request, value: { kind: "unavailable" } });
          return;
        }
        url = URL.createObjectURL(image.blob);
        const { width, height } = image;
        setResult({
          request,
          release,
          value: { kind: "image", url, width, height, ready: false },
        });
      } catch (error) {
        if (!lifetime.aborted) {
          setResult({ request, value: { kind: "failed", error } });
        }
      }
    };
    void load();
    return () => controller.abort();
  }, [request]);
  const value = result?.request === request ? result.value : undefined;
  const finish = (value: Result) =>
    setResult((current) =>
      current && current === result ? { ...current, value } : current,
    );
  return {
    ready: value?.kind === "image" && value.ready,
    value,
    retry: () => setAttempt((n) => n + 1),
    onLoad() {
      if (value?.kind === "image" && !value.ready) {
        finish({ ...value, ready: true });
      }
    },
    onError() {
      if (value?.kind !== "image") return;
      result?.release?.();
      finish({ kind: "unavailable" });
    },
  };
}

export interface AsyncImageProps {
  image: ReturnType<typeof useAsyncImage>;
  alt: string;
  loading?: "eager" | "lazy";
  labels: EvidenceImageLabels & { loading: string; unavailable: string };
  retry?: {
    label: string;
    failed: string;
    details: string;
    describe(error: unknown): string;
  };
}

export function AsyncImage({
  image,
  labels,
  alt,
  retry,
  loading,
}: AsyncImageProps) {
  const group = useRef<HTMLElement>(null);
  const { value } = image;
  let content;
  if (!value) {
    content = (
      <SkeletonGroup
        label={alt && !retry ? `${alt} · ${labels.loading}` : labels.loading}
      >
        <Skeleton {...stylex.props(styles.placeholder)} />
      </SkeletonGroup>
    );
  } else if (value.kind === "image") {
    content = (
      <EvidenceImage
        src={value.url}
        width={value.width}
        height={value.height}
        loading={loading}
        decoding="async"
        alt={alt}
        labels={labels}
        onLoad={image.onLoad}
        onError={image.onError}
      />
    );
  } else if (retry) {
    content = (
      <>
        <Notice
          status="warning"
          action={{
            label: retry.label,
            onClick: image.retry,
            finalFocus: group,
          }}
        >
          {value.kind === "failed" ? retry.failed : labels.unavailable}
        </Notice>
        {value.kind === "failed" && (
          <Disclosure summary={retry.details}>
            <RecordBody>{retry.describe(value.error)}</RecordBody>
          </Disclosure>
        )}
      </>
    );
  } else {
    if (value.kind === "failed") throw value.error;
    return <ImageNotice label={alt} detail={labels.unavailable} />;
  }
  return retry ? (
    <RecordGroup ref={group} aria-label={alt || labels.view} tabIndex={-1}>
      {content}
    </RecordGroup>
  ) : (
    content
  );
}
