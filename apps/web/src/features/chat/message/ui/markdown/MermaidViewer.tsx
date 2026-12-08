import { iconGlyph } from "@/ui/icons/index";
import * as stylex from "@stylexjs/stylex";
import { useId, useMemo, useState } from "react";
import { TransformWrapper, TransformComponent } from "react-zoom-pan-pinch";
import { useT } from "@/lib/i18n/index";
import { Button, selectionTransition, Tooltip, Icon, ToggleButton } from "@flame/ui";
import { space, type as typeStep } from "@flame/ui/tokens.stylex";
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
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    flexShrink: 0,
    gap: space.s2,
    padding: space.s2,
  },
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
  const [percentage, setPercentage] = useState(100);
  const updatePercentage = (scale: number) => setPercentage(Math.round(scale * 100));
  const scaleLabel = `${percentage}%`;
  const centerLabel = t("message.mermaid.centerActualSize");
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
        onTransform={(_, { scale }) => updatePercentage(scale)}
        onInit={(controls) => {
          void controls.fitToView({ maxScale: 1, animationTime: 0 });
          updatePercentage(controls.state.scale);
        }}
      >
        {(controls) => (
          <>
            <div {...stylex.props(styles.bar, typeStep.uiSm)}>
              <Button
                onClick={() =>
                  void controls.fitToView(
                    selectionTransition.duration === 0
                      ? { maxScale: 1, animationTime: 0 }
                      : { maxScale: 1 },
                  )
                }
                variant="ghost"
              >
                {t("message.mermaid.fit")}
              </Button>
              <Button
                aria-label={`${scaleLabel}, ${centerLabel}`}
                title={centerLabel}
                onClick={() =>
                  void controls.centerView(1, selectionTransition.duration === 0 ? 0 : undefined)
                }
                variant="ghost"
              >
                {scaleLabel}
              </Button>
              <Tooltip>
                <Button
                  aria-label={t("message.mermaid.zoomOut")}
                  onClick={() =>
                    void controls.zoomOut(
                      undefined,
                      selectionTransition.duration === 0 ? 0 : undefined,
                    )
                  }
                  variant="ghost"
                  isIconOnly
                  size="md"
                >
                  <Icon glyph={iconGlyph("zoom-out")} size="md" />
                </Button>
                <Tooltip.Content>{t("message.mermaid.zoomOut")}</Tooltip.Content>
              </Tooltip>
              <Tooltip>
                <Button
                  aria-label={t("message.mermaid.zoomIn")}
                  onClick={() =>
                    void controls.zoomIn(
                      undefined,
                      selectionTransition.duration === 0 ? 0 : undefined,
                    )
                  }
                  variant="ghost"
                  isIconOnly
                  size="md"
                >
                  <Icon glyph={iconGlyph("zoom-in")} size="md" />
                </Button>
                <Tooltip.Content>{t("message.mermaid.zoomIn")}</Tooltip.Content>
              </Tooltip>
              <ToggleButton pressed={hand} onPressedChange={setHand} variant="ghost">
                {t("message.mermaid.pan")}
              </ToggleButton>
              <Tooltip>
                <Button
                  aria-label={t("common.close")}
                  onClick={onClose}
                  variant="ghost"
                  isIconOnly
                  size="md"
                >
                  <Icon glyph={iconGlyph("x")} size="md" />
                </Button>
                <Tooltip.Content>{t("common.close")}</Tooltip.Content>
              </Tooltip>
            </div>
            <div {...stylex.props(styles.port)} data-slot="mermaid-full">
              <TransformComponent
                wrapperProps={viewportProps}
                wrapperClass={
                  stylex.props(styles.viewportFocus, hand && styles.handCursor).className
                }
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
          </>
        )}
      </TransformWrapper>
    </div>
  );
}
