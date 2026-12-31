import * as stylex from "@stylexjs/stylex";
import { useCallback, useRef, useState, type ComponentProps } from "react";
import { companion, mark, plush } from "@flame/brand-assets";
import { codeLabels, createTranslator, imageLabels } from "@flame/component-sdk";
import {
  Link,
  ResourceLink,
  RecordBody,
  AsyncImage,
  Button,
  Callout,
  CodeBlock,
  copyText,
  EvidenceImage,
  FigureFrame,
  FigureViewer,
  ImageGallery,
  ImageGrid,
  ImageViewport,
  Markdown,
  PageStepper,
  Prose,
  ProseCell,
  ProseHeaderCell,
  SourceDetails,
  TableReader,
  useAsyncImage,
  type CalloutKind,
} from "@flame/ui";
import { color, surface } from "@flame/ui/tokens.stylex";
import { CopyFeedback } from "./foundationClipboard";
import { foundationMessages } from "./foundationMessages";
import { foundationStyles as styles } from "./foundationStyles";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps } from "./story";

const SHORT_CODE = "const result = await preview.read();\nreturn result;";
const LONG_CODE = [
  'type Preview = Readonly<{ id: string; title: string; state: "ready" | "loading" }>;',
  "",
  "function describe(preview: Preview): string {",
  "  return `${preview.id}: ${preview.title} (${preview.state}) — this intentionally long source line demonstrates the shared reader and its wrap control.`;",
  "}",
].join("\n");

const MARKDOWN: Record<LabExampleProps["locale"], string> = {
  en: `# Keep the totals

Exported reports lost their totals when a report used **more than one currency**. The [finance team](https://example.com/finance) found it.[^1]

## What changed

- \`totals\` adds amounts as decimals
  1. one total for each currency
  2. in the order they first appear
- the file states its *encoding*

- [x] Exported a report with three currencies
- [ ] Opened it in the spreadsheet

> The old total was never right.

> [!WARNING]
> The importer reads the last line as a payment.

\`\`\`ts title=totals.ts
export const total = amounts.reduce(add, ZERO);
\`\`\`

| File | Before | After |
| --- | ---: | ---: |
| \`csv.js\` | 3.1 kB | 3.6 kB |
| \`totals.js\` | 0.9 kB | 1.2 kB |
| \`legacy.js\` | 0.1 kB | – |

<details>
<summary>How it was checked</summary>

Press <kbd>⌘</kbd> <kbd>E</kbd> to export, then compare each line. ![The exported file](https://example.com/export.png)

</details>

[^1]: Their importer stops at the first wrong total.
`,
  "zh-CN": `# 保留总计

报表用到**不止一种货币：**导出后总计就会丢失。这是[财务团队](https://example.com/finance)发现的。[^1]

## 改了什么

- \`totals\` 改用十进制相加
  1. 每种货币一个总计
  2. 按首次出现的顺序排列
- 文件写明了*编码*

- [x] 导出一份包含三种货币的报表
- [ ] 用财务团队的表格软件打开

> 原来的总计从来就不对。

> [!WARNING]
> 导入程序会把最后一行当成一笔付款。

\`\`\`ts title=totals.ts
export const total = amounts.reduce(add, ZERO);
\`\`\`

| 文件 | 改动前 | 改动后 |
| --- | ---: | ---: |
| \`csv.js\` | 3.1 kB | 3.6 kB |
| \`totals.js\` | 0.9 kB | 1.2 kB |
| \`legacy.js\` | 0.1 kB | – |

<details>
<summary>如何验证</summary>

按 <kbd>⌘</kbd> <kbd>E</kbd> 导出，然后逐行对比。![导出的文件](https://example.com/export.png)

</details>

[^1]: 导入程序遇到第一个错误的总计就会停下。
`,
};

function calloutKind(value: string): CalloutKind {
  const { note, tip, important, warning, caution } = views;
  if (
    value === note.id ||
    value === tip.id ||
    value === important.id ||
    value === warning.id ||
    value === caution.id
  ) {
    return value;
  }
  throw new Error(`unknown foundation callout: ${value}`);
}

export function ResourceLinkExample({ locale, variant }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const address = "https://example.com/notes/eastern-bank/first-crossing?day=2026-07-18";
  if (variant === views.inline.id) {
    return (
      <RecordBody>
        {copy.readerTitle} ·{" "}
        <Link.External href={address} quiet>
          {copy.bankFerry}
        </Link.External>
      </RecordBody>
    );
  }
  if (variant === views.plain.id) return <ResourceLink uri={address} />;
  return (
    <ResourceLink
      uri={variant === views.readOnly.id ? "urn:archive:notes:eastern-bank:0545" : address}
      title={copy.bankFerry}
      description={copy.ferryNote}
    />
  );
}

export function SourceDetailsExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const t = createTranslator({}, locale);
  const long = variant === views.long.id;
  return (
    <CopyFeedback locale={locale} observe={observe}>
      <SourceDetails
        summary={long ? copy.exampleCode : copy.disclosure}
        language={long ? "typescript" : "json"}
        labels={codeLabels(t, t(long ? "common.copyCode" : "common.copyDetails"))}
      >
        {long
          ? LONG_CODE
          : () => JSON.stringify({ time: "05:45", passengers: 37, bicycles: 6 }, null, 2)}
      </SourceDetails>
    </CopyFeedback>
  );
}

export function CodeExample({ variant, locale }: LabExampleProps) {
  const copy = foundationMessages[locale];
  return (
    <CodeBlock
      label={copy.exampleCode}
      language="typescript"
      caption="preview.ts"
      labels={codeLabels(createTranslator({}, locale))}
    >
      {variant === views.long.id ? LONG_CODE : SHORT_CODE}
    </CodeBlock>
  );
}

export function TableReaderExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const t = createTranslator({}, locale);
  const wide = variant === views.wideTable.id;
  const days = variant === views.scrolling.id ? 60 : 4;
  const header = wide
    ? [
        copy.tableDay,
        ...Array.from({ length: 13 }, (_, i) => String(i + 6).padStart(2, "0") + ":00"),
      ]
    : [copy.tableDay, copy.passengers, copy.bikes];
  const day = new Intl.DateTimeFormat(locale, { month: "short", day: "numeric", timeZone: "UTC" });
  const rows = Array.from({ length: days }, (_, index) => {
    const counts = Array.from({ length: 13 }, (_, i) => (index * 23 + i * 17 + 14) % 41);
    const totals = wide ? counts : [counts.reduce((sum, n) => sum + n, 0), (index * 7) % 19];
    return [day.format(Date.UTC(2026, 4, index + 1)), ...totals];
  });
  return (
    <TableReader
      labels={{
        preview: wide ? copy.passengers : copy.ferryTraffic,
        content: copy.ferryMeasures,
        expand: copy.tableZoom,
        viewFull: copy.tableAll,
        close: copy.close,
        rows: (count) => copy.tableRows.replace("{count}", String(count)),
      }}
      copy={{
        label: copy.tableCopy,
        copiedLabel: t("common.copied"),
        material: () => [header, ...rows].map((row) => row.join("\t")).join("\n"),
        write: ({ plainText }) => {
          observe("copy", rows.length);
          return copyText(plainText);
        },
      }}
    >
      <thead>
        <tr>
          {header.map((label, index) => (
            <ProseHeaderCell key={label} scope="col" numeric={wide && index > 0}>
              {label}
            </ProseHeaderCell>
          ))}
        </tr>
      </thead>
      <tbody>
        {rows.map(([date, ...values]) => (
          <tr key={date}>
            <ProseHeaderCell scope="row" numeric>
              {date}
            </ProseHeaderCell>
            {values.map((value, index) => (
              <ProseCell key={header[index + 1]} numeric>
                {value}
              </ProseCell>
            ))}
          </tr>
        ))}
      </tbody>
    </TableReader>
  );
}

export function MarkdownExample({ variant, locale }: LabExampleProps) {
  return (
    <Markdown
      html
      scale={
        variant === views.record.id ? "record" : variant === views.reply.id ? "message" : "page"
      }
    >
      {MARKDOWN[locale]}
    </Markdown>
  );
}

export function CalloutExample({ variant, locale }: LabExampleProps) {
  const copy = foundationMessages[locale];
  return (
    <Callout kind={calloutKind(variant)}>
      <p>{copy.calloutBody}</p>
    </Callout>
  );
}

const isTall = (variant: string) => variant === views.downScroll.id;
const routeWidth = (variant: string) => (isTall(variant) ? 280 : 1040);

function RouteDrawing({
  variant,
  locale,
  ...drawing
}: Pick<LabExampleProps, "variant" | "locale"> & Pick<ComponentProps<"svg">, "className">) {
  const copy = foundationMessages[locale];
  const vertical = isTall(variant);
  const width = routeWidth(variant);
  const height = vertical ? 728 : 280;
  const stops = [
    [copy.flowDock, "08:10", 100, 180],
    [copy.flowBridge, "08:22", 400, 80],
    [copy.flowMill, "08:40", 680, 180],
    [copy.flowLake, "08:55", 940, 180],
  ] as const;
  const line =
    "M100 180 H240 Q270 180 300 150 L350 100 Q370 80 400 80 H520 Q550 80 580 110 L620 150 Q650 180 680 180 H940";
  return (
    <svg
      {...drawing}
      width={width}
      height={height}
      viewBox={`0 0 ${width} ${height}`}
      role="img"
      aria-label={copy.flowRoute}
    >
      <g
        transform={vertical ? "matrix(0 0.7 1 0 0 0)" : undefined}
        fill="none"
        strokeLinecap="round"
      >
        <path d={line} stroke={surface.accentSoft} strokeWidth={28} />
        <path d={line} stroke={color.accent} strokeWidth={5} />
      </g>
      {stops.map(([stop, time, along, across]) => {
        const left = across > width / 2;
        const x = vertical ? (left ? -34 : 34) : 0;
        return (
          <g
            key={stop}
            textAnchor={vertical ? (left ? "end" : "start") : "middle"}
            transform={
              vertical ? `translate(${across} ${along * 0.7})` : `translate(${along} ${across})`
            }
          >
            <circle r="12" fill={surface.canvas} stroke={color.accent} strokeWidth={5} />
            <text x={x} y={vertical ? -3 : -34} fontSize={26} fill={color.foreground}>
              {stop}
            </text>
            <text x={x} y={vertical ? 26 : 49} fontSize={22} fill={color.muted}>
              {time}
            </text>
          </g>
        );
      })}
    </svg>
  );
}

function RouteViewer(view: Pick<LabExampleProps, "variant" | "locale">) {
  const copy = foundationMessages[view.locale];
  return (
    <FigureViewer
      label={copy.flowRoute}
      labels={{
        open: copy.figureOpen,
        pan: copy.figurePan,
        close: copy.close,
        fit: copy.figureFit,
        zoomIn: copy.figureIn,
        zoomOut: copy.figureOut,
        actualSize: imageLabels(createTranslator({}, view.locale)).actualSize,
      }}
    >
      <RouteDrawing {...view} />
    </FigureViewer>
  );
}

export function FigureViewerExample({ variant, locale }: LabExampleProps) {
  const view = { variant, locale };
  return (
    <div {...stylex.props(styles.stack)}>
      <div {...stylex.props(styles.row)}>
        {foundationMessages[locale].flowRoute}
        <RouteViewer {...view} />
      </div>
      <RouteDrawing {...view} {...stylex.props(styles.route)} />
    </div>
  );
}

export function FigureFrameExample({ variant, locale }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const view = { variant, locale };
  return (
    <Prose scale="message">
      <p>{copy.readerBody}</p>
      <FigureFrame
        label={copy.flowRoute}
        width={routeWidth(variant)}
        actions={<RouteViewer {...view} />}
      >
        <RouteDrawing {...view} />
      </FigureFrame>
      <p>{copy.calloutBody}</p>
    </Prose>
  );
}

export function ImageExample({ variant, locale }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const labels = imageLabels(createTranslator({}, locale));
  if (variant === views.viewport.id) {
    return (
      <div {...stylex.props(styles.image)}>
        <ImageViewport
          image={{ src: companion, alt: copy.image }}
          label={copy.image}
          labels={labels}
        />
      </div>
    );
  }
  return (
    <EvidenceImage
      src={variant === views.damaged.id ? "data:image/png;base64,AA==" : companion}
      alt={copy.image}
      labels={labels}
      unavailable={copy.imageUnavailable}
    />
  );
}

function sampleImages(locale: LabExampleProps["locale"]) {
  const copy = foundationMessages[locale];
  return [
    { id: "companion", src: companion, alt: copy.image },
    { id: "plush", src: plush, alt: copy.plush },
    { id: "mark", src: mark, alt: copy.mark },
  ];
}

export function AsyncImageExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const t = createTranslator({}, locale);
  const [page, setPage] = useState(1);
  const images = sampleImages(locale);
  const current = images[page - 1]!;
  const first = useRef(true);
  const read = useCallback(
    async (src: string, signal: AbortSignal) => {
      if (variant === views.missingImage.id) return;
      const response = await fetch(src, { signal });
      if (first.current) {
        first.current = false;
        if (variant === views.retry.id) throw new Error(copy.imageInterrupted);
        if (variant === views.damaged.id) return { blob: new Blob(["?"], { type: "image/png" }) };
      }
      return { blob: await response.blob() };
    },
    [variant, copy],
  );
  const image = useAsyncImage(current.src, variant === views.loading.id ? undefined : read);
  return (
    <div {...stylex.props(styles.stack)}>
      {variant === views.ready.id && (
        <PageStepper
          page={page}
          pages={images.length}
          labels={{ page: copy.imageType, previous: copy.previousImage, next: copy.nextImage }}
          onPageChange={(next) => {
            setPage(next);
            observe("page", next);
          }}
        />
      )}
      <AsyncImage
        image={image}
        alt={current.alt}
        labels={{
          ...imageLabels(t),
          loading: t("common.loading"),
          unavailable: copy.imageUnavailable,
        }}
        retry={
          variant === views.missingImage.id
            ? undefined
            : {
                label: t("common.retry"),
                failed: copy.imageLoadFailed,
                details: t("common.technicalDetails"),
                describe: (error) => (error instanceof Error ? error.message : String(error)),
              }
        }
      />
    </div>
  );
}

export function ImageGridExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const t = createTranslator({}, locale);
  const images = sampleImages(locale);
  const single = variant === views.single.id;
  const refuse = useRef(variant === views.retry.id);
  return (
    <ImageGrid
      label={copy.imageType}
      images={single ? images.slice(0, 1) : images}
      labels={{
        ...imageLabels(t),
        previous: copy.previousImage,
        next: copy.nextImage,
        preview: (name) => copy.imageOpen.replace("{name}", name),
      }}
      download={
        single
          ? undefined
          : {
              format: "PNG",
              label: (name) => copy.imageDownload.replace("{name}", name),
              retryLabel: t("common.retry"),
              failure: (name) => ({
                title: copy.imageSaveFailed.replace("{name}", name),
                message: copy.imageReadOnly,
              }),
              async save({ id }) {
                observe("download", id);
                if (variant === views.pending.id) {
                  await new Promise((resolve) => setTimeout(resolve, 2000));
                }
                if (refuse.current) {
                  refuse.current = false;
                  throw new Error(copy.imageReadOnly);
                }
              },
            }
      }
    />
  );
}

export function ImageGalleryExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const labels = imageLabels(createTranslator({}, locale));
  const [open, setOpen] = useState(false);
  const [index, setIndex] = useState(0);
  const [refused, setRefused] = useState(false);
  const images = sampleImages(locale);
  const image = images[index]!;
  const gallery = variant === views.gallery.id;
  function change(next: boolean) {
    if (next) setRefused(false);
    setOpen(next);
    observe("openChange", next);
  }
  return (
    <ImageGallery
      open={open}
      onOpenChange={change}
      image={image}
      label={image.alt}
      labels={labels}
      trigger={<Button>{image.alt}</Button>}
      navigation={
        gallery
          ? {
              index,
              count: images.length,
              previousLabel: copy.previousImage,
              nextLabel: copy.nextImage,
              onIndexChange: (next) => {
                setIndex(next);
                observe("image", next + 1);
              },
            }
          : undefined
      }
      action={
        gallery
          ? undefined
          : {
              label: copy.chooseImage,
              failure: refused ? { message: copy.imageRefused } : undefined,
              onClick: () => {
                const accepted = variant !== views.retry.id || refused;
                observe("choose", accepted);
                if (accepted) {
                  change(false);
                } else {
                  setRefused(true);
                }
              },
            }
      }
    />
  );
}
