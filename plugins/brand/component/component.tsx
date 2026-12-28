import * as token from "@flame/ui/tokens.stylex";
import { companion, FLAME_ORANGE, mark, plush } from "@flame/brand-assets";
import {
  failureText,
  imageLabels,
  type PluginComponentProps,
  useTranslator,
} from "@flame/component-sdk";
import {
  Disclosure,
  DocumentBody,
  ImageGrid,
  InlineLiteral,
  PanelSection,
} from "@flame/ui";
import { en } from "./locales/en";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { de } from "./locales/de";

const CATALOGS = { en, zh, "zh-TW": zhTW, ja, ko, es, fr, de };
const assets = [
  { id: "mark", source: mark },
  { id: "companion", source: companion },
  { id: "plush", source: plush },
];
const hex = FLAME_ORANGE.toUpperCase();
const rgb = [1, 3, 5]
  .map((offset) => Number.parseInt(hex.slice(offset, offset + 2), 16))
  .join(", ");

function pngBytes(source: string): Uint8Array {
  const prefix = "data:image/png;base64,";
  if (!source.startsWith(prefix))
    throw new Error("brand: PNG was not embedded by the component build");
  return Uint8Array.from(atob(source.slice(prefix.length)), (value) =>
    value.charCodeAt(0),
  );
}

export function Brand({ context, locale }: PluginComponentProps) {
  const t = useTranslator(CATALOGS, locale);
  return (
    <>
      <PanelSection title={t("assets")}>
        <ImageGrid
          label={t("assets")}
          images={assets.map(({ id, source }) => ({
            id,
            src: source,
            alt: t(`${id}.title`),
          }))}
          labels={{
            ...imageLabels(t),
            preview: (name) => t("preview", { name }),
            previous: t("previous"),
            next: t("next"),
          }}
          download={{
            format: "PNG",
            label: (name) => t("downloadPng", { name }),
            retryLabel: t("common.retry"),
            failure: (name, error) => ({
              title: t("downloadFailed", { name }),
              message: failureText(error, t),
            }),
            async save({ id, src }) {
              if (context.signal.aborted) return;
              await context.saveFile({
                filename: `flame-${id}.png`,
                mime: "image/png",
                bytes: pngBytes(src),
              });
            },
          }}
        />
      </PanelSection>
      <PanelSection title={t("color.title")}>
        <div
          style={{
            display: "flex",
            alignItems: "center",
            gap: token.layout.contentGap,
          }}
        >
          <span
            aria-hidden
            style={{
              width: "clamp(2.5rem, 16%, 4rem)",
              aspectRatio: "1",
              flexShrink: 0,
              borderRadius: token.radius.lg,
              backgroundColor: FLAME_ORANGE,
            }}
          />
          <div style={{ minWidth: 0 }}>
            <strong>{t("color.name")}</strong>
            <div
              style={{
                display: "flex",
                flexWrap: "wrap",
                columnGap: token.space.s4,
                fontSize: token.fontSize.uiSm,
              }}
            >
              {[
                [hex, t("copyHex")],
                [`rgb(${rgb})`, t("copyRgb")],
              ].map(([value, label]) => (
                <InlineLiteral
                  key={value}
                  copy={{ label, copiedLabel: t("common.copied") }}
                >
                  {value}
                </InlineLiteral>
              ))}
            </div>
          </div>
        </div>
      </PanelSection>
      <Disclosure summary={t("guidelines.title")} style={{ maxWidth: "42rem" }}>
        <DocumentBody>
          <ul>
            <li>{t("guidelines.shape")}</li>
            <li>{t("guidelines.color")}</li>
          </ul>
        </DocumentBody>
      </Disclosure>
    </>
  );
}
