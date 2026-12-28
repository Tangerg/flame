import * as token from "@flame/ui/tokens.stylex";
import { useRef, useState } from "react";
import { companion, FLAME_ORANGE, mark, plush } from "@flame/brand-assets";
import {
  failureText,
  imageLabels,
  type PluginComponentProps,
  useTranslator,
} from "@flame/component-sdk";
import { Download } from "@flame/icons/react";
import {
  Button,
  ButtonPrimitive,
  CopyButton,
  Disclosure,
  DocumentBody,
  Icon,
  ImageGallery,
  Notice,
  PanelSection,
  Tile,
  TileGrid,
  useFocusReturn,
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
  const { openedFrom, finalFocus } = useFocusReturn();
  const [preview, setPreview] = useState({ open: false, index: 0 });
  const active = assets[preview.index];
  const activeName = t(`${active.id}.title`);
  const saving = useRef(false);
  const retryTarget = useRef<HTMLButtonElement>(null);
  const [savingID, setSavingID] = useState<string>();
  const [failure, setFailure] = useState<{
    asset: (typeof assets)[number];
    error: unknown;
  }>();

  async function download(asset: (typeof assets)[number]) {
    if (saving.current || context.signal.aborted) return;
    saving.current = true;
    setSavingID(asset.id);
    setFailure(undefined);
    try {
      await context.saveFile({
        filename: `flame-${asset.id}.png`,
        mime: "image/png",
        bytes: pngBytes(asset.source),
      });
    } catch (error) {
      if (!context.signal.aborted) setFailure({ asset, error });
    } finally {
      saving.current = false;
      if (!context.signal.aborted) setSavingID(undefined);
    }
  }

  const failureNotice = failure && {
    title: t("downloadFailed", { name: t(`${failure.asset.id}.title`) }),
    message: failureText(failure.error, t),
    action: {
      label: t("common.retry"),
      onClick: () => void download(failure.asset),
    },
  };
  return (
    <>
      <PanelSection title={t("assets")}>
        {failureNotice && !preview.open && (
          <Notice
            status="danger"
            title={failureNotice.title}
            action={{ ...failureNotice.action, finalFocus: retryTarget }}
          >
            {failureNotice.message}
          </Notice>
        )}
        <TileGrid
          aria-label={t("assets")}
          style={{
            gridTemplateColumns: "repeat(3,minmax(0,1fr))",
            maxWidth: "42rem",
          }}
        >
          {assets.map((asset, index) => {
            const name = t(`${asset.id}.title`);
            return (
              <Tile
                key={asset.id}
                unframed
                visual={
                  <ButtonPrimitive
                    aria-haspopup="dialog"
                    onClick={(event) => {
                      openedFrom(event.currentTarget);
                      setPreview({ open: true, index });
                    }}
                    aria-label={t("preview", { name })}
                    data-focus-outset=""
                    style={{
                      width: "100%",
                      maxWidth: "11rem",
                      cursor: "zoom-in",
                      borderRadius: token.radius.lg,
                    }}
                  >
                    <img
                      src={asset.source}
                      alt=""
                      style={{
                        display: "block",
                        width: "100%",
                        aspectRatio: "1",
                        objectFit: "contain",
                      }}
                    />
                  </ButtonPrimitive>
                }
              >
                <strong>{name}</strong>
                <Button
                  disabled={savingID !== undefined && savingID !== asset.id}
                  aria-label={t("downloadPng", { name })}
                  ref={failure?.asset === asset ? retryTarget : undefined}
                  onClick={() => void download(asset)}
                  variant="tertiary"
                  size="sm"
                  isPending={savingID === asset.id}
                >
                  <Icon glyph={Download} />
                  PNG
                </Button>
              </Tile>
            );
          })}
        </TileGrid>
        <ImageGallery
          open={preview.open}
          onOpenChange={(open) =>
            setPreview((current) => ({ ...current, open }))
          }
          finalFocus={finalFocus}
          image={{ src: active.source, alt: activeName }}
          label={activeName}
          labels={imageLabels(t)}
          navigation={{
            index: preview.index,
            count: assets.length,
            previousLabel: t("previous"),
            nextLabel: t("next"),
            onIndexChange: (index) =>
              setPreview((current) => ({ ...current, index })),
          }}
          action={{
            icon: Download,
            label: t("downloadPng", { name: activeName }),
            isPending: savingID === active.id,
            disabled: savingID !== undefined && savingID !== active.id,
            onClick: () => void download(active),
            failure: failureNotice,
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
              }}
            >
              {[
                [hex, t("copyHex")],
                [`rgb(${rgb})`, t("copyRgb")],
              ].map(([value, label]) => (
                <div
                  key={value}
                  style={{
                    display: "flex",
                    alignItems: "center",
                    gap: token.space.s1,
                    minWidth: 0,
                  }}
                >
                  <code
                    style={{
                      userSelect: "all",
                      overflowWrap: "anywhere",
                      fontSize: token.fontSize.uiSm,
                      fontFamily: token.font.mono,
                    }}
                  >
                    {value}
                  </code>
                  <CopyButton
                    material={value}
                    label={label}
                    copiedLabel={t("common.copied")}
                  />
                </div>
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
