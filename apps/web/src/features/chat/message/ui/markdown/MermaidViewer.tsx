import { Hand, X } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { useId, useMemo, useState } from "react";
import { TransformWrapper, TransformComponent } from "react-zoom-pan-pinch";
import { useT } from "@/lib/i18n/index";
import { ZoomControls, Tooltip, Icon, ToggleButton } from "@flame/ui";
import { space } from "@flame/ui/tokens.stylex";
import { copyMermaidSvg, type RenderedMermaidSvg } from "./mermaid";
const styles = stylex.create({
  root: {
    display: "flex",
    minHeight: 0,
    minWidth: 0,
    height: "100%",
    width: "100%",
    flexDirection: "column",
  },
  bar: {
    display: "grid",
    gridTemplateColumns: "1fr auto 1fr",
    alignItems: "center",
    flexShrink: 0,
    gap: space.s2,
    padding: space.s2,
  },
  pan: { justifySelf: "start" },
  close: { justifySelf: "end" },
  port: { flex: 1, minHeight: 0, overflow: "hidden" },
  viewportFocus: {
    ":focus-visible:not([data-chrome-focus]):not([contenteditable])": {
      outline: "none",
      "::after": {
        content: "",
        position: "absolute",
        inset: 0,
        zIndex: 1,
        pointerEvents: "none",
        outline: "var(--focus-ring)",
        outlineOffset: "var(--focus-inset-offset)",
      },
    },
  },
  handCursor: { cursor: { default: "grab", ":active": "grabbing" } },
});
export function MermaidViewer({ svg, onClose }: { svg: RenderedMermaidSvg; onClose(): void }) {
  const t = useT();
  const id = useId().replace(/[^A-Za-z0-9_-]/g, "_");
  const displayed = useMemo(() => copyMermaidSvg(svg, `viewer-${id}`), [svg, id]);
  const [hand, setHand] = useState(false);
  const viewportProps = {
    role: "region",
    "aria-label": t("markdown.diagram"),
    "aria-keyshortcuts": "ArrowUp ArrowDown ArrowLeft ArrowRight",
    "data-focus-inset": "",
  } as const;
  return (
    <div {...stylex.props(styles.root)}>
      <TransformWrapper
        minScale={0.01}
        maxScale={16}
        panning={{ activationKeys: hand ? [] : [" "] }}
        doubleClick={{ disabled: true }}
        keyboard={{ disabled: false, excluded: ["text", "a", "button", "input", "textarea"] }}
        onInit={(controls) => {
          void controls.fitToView({ maxScale: 1, animationTime: 0 });
        }}
      >
        <div {...stylex.props(styles.bar)}>
          <Tooltip>
            <ToggleButton
              aria-label={t("message.mermaid.pan")}
              pressed={hand}
              onPressedChange={setHand}
              variant="ghost"
              isIconOnly
              size="md"
              {...stylex.props(styles.pan)}
            >
              <Icon glyph={Hand} />
            </ToggleButton>
            <Tooltip.Content>{t("message.mermaid.pan")}</Tooltip.Content>
          </Tooltip>
          <ZoomControls
            labels={{
              zoomOut: t("message.mermaid.zoomOut"),
              zoomIn: t("message.mermaid.zoomIn"),
              fit: t("message.mermaid.fit"),
              actualSize: t("message.media.centerActualSize"),
            }}
          />
          <Tooltip.Button
            aria-label={t("common.close")}
            onClick={onClose}
            variant="ghost"
            isIconOnly
            size="md"
            {...stylex.props(styles.close)}
          >
            <Icon glyph={X} />
          </Tooltip.Button>
        </div>
        <div {...stylex.props(styles.port)} data-slot="mermaid-full">
          <TransformComponent
            wrapperProps={viewportProps}
            wrapperClass={stylex.props(styles.viewportFocus, hand && styles.handCursor).className}
            wrapperStyle={{ width: "100%", height: "100%" }}
            contentStyle={{
              width: "max-content",
              height: "max-content",
              userSelect: hand ? "none" : "text",
            }}
          >
            <div
              role="img"
              aria-label={t("markdown.diagram")}
              dangerouslySetInnerHTML={{ __html: displayed }}
            />
          </TransformComponent>
        </div>
      </TransformWrapper>
    </div>
  );
}
