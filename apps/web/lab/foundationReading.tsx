import * as stylex from "@stylexjs/stylex";
import { useRef, useState } from "react";
import { companion, mark, plush } from "@flame/brand-assets";
import { codeLabels, createTranslator, imageLabels } from "@flame/component-sdk";
import {
  Button,
  Callout,
  CodeBlock,
  copyText,
  EvidenceImage,
  ImageGallery,
  ImageGrid,
  ImageViewport,
  Markdown,
  TableReader,
  type CalloutKind,
} from "@flame/ui";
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
  )
    return value;
  throw new Error(`unknown foundation callout: ${value}`);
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
            <th key={label} scope="col" data-numeric={wide && index > 0 ? "" : undefined}>
              {label}
            </th>
          ))}
        </tr>
      </thead>
      <tbody>
        {rows.map(([date, ...values]) => (
          <tr key={date}>
            <th scope="row" data-numeric="">
              {date}
            </th>
            {values.map((value, index) => (
              <td key={header[index + 1]} data-numeric="">
                {value}
              </td>
            ))}
          </tr>
        ))}
      </tbody>
    </TableReader>
  );
}

export function MarkdownExample({ variant, locale }: LabExampleProps) {
  return (
    <Markdown html size={variant === views.record.id ? "sm" : "md"}>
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

export function ImageExample({ variant, locale }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const labels = imageLabels(createTranslator({}, locale));
  if (variant === views.viewport.id)
    return (
      <div {...stylex.props(styles.image)}>
        <ImageViewport
          image={{ src: companion, alt: copy.image }}
          label={copy.image}
          labels={labels}
        />
      </div>
    );
  return <EvidenceImage src={companion} alt={copy.image} labels={labels} />;
}

function sampleImages(locale: LabExampleProps["locale"]) {
  const copy = foundationMessages[locale];
  return [
    { id: "companion", src: companion, alt: copy.image },
    { id: "plush", src: plush, alt: copy.plush },
    { id: "mark", src: mark, alt: copy.mark },
  ];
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
                if (variant === views.pending.id)
                  await new Promise((resolve) => setTimeout(resolve, 2000));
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
  const [open, setOpen] = useState(true);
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
                if (accepted) change(false);
                else setRefused(true);
              },
            }
      }
    />
  );
}
