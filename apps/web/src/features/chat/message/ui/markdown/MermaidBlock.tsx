import * as stylex from "@stylexjs/stylex";
import {
  startTransition,
  useCallback,
  useEffect,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import {
  actionVisibility,
  ActivityLine,
  CodeActions,
  FigureViewer,
  ScrollFrame,
  useContentVisible,
} from "@flame/ui";
import { useRuntimeAway } from "@/features/connection/public/serviceStatus";
import { CodeArtifact } from "@/ui/index";
import { iconGlyph } from "@/ui/icons/index";
import { useCodeActionLabels } from "@/ui/atoms/codeActionLabels";
import { useReadingTypography } from "@/lib/appearance";
import { useT } from "@/lib/i18n/index";
import { useStartupHold } from "@/lib/startup";
import { clsx } from "clsx";
import { motion, radius, space, surface } from "@flame/ui/tokens.stylex";
import { artifactMargin } from "@/ui/atoms/artifact-frame";
import { useStepResize } from "@/ui/atoms/use-step-resize";
import { knownDiagramSize } from "./diagramSize";
import {
  copyMermaidSvg,
  type Diagram,
  drawnMermaid,
  renderMermaid,
  type RenderedMermaidSvg,
} from "./mermaid";

const appear = stylex.keyframes({ from: { opacity: 0 } });

// It takes the free room beside the text before its labels get smaller.
const figureWidth = "max(100%, min(var(--diagram-width, 0px), var(--figure-room, 0px)))";

const mb = stylex.create({
  sourceText: { whiteSpace: "pre-wrap" },
  pending: { height: space.s24 },
  figure: {
    position: "relative",
    width: figureWidth,
    marginInline: `calc((100% - ${figureWidth}) / 2)`,
  },
  natural: (width: number) => ({ "--diagram-width": `${width}px` }),
  // They lie over the drawing, which can reach into the corner.
  actions: {
    position: "absolute",
    zIndex: 1,
    insetBlockStart: space.s1,
    insetInlineEnd: space.s1,
    borderRadius: radius.button,
    backgroundColor: surface.card,
    transitionProperty: "opacity",
    transitionDuration: motion.fast,
    transitionTimingFunction: motion.easeOut,
  },
  // A tall diagram scrolls within its block like code, so the reply after it stays near.
  stage: {
    maxHeight: "min(36rem, 70dvh)",
    overscrollBehavior: "contain auto",
    // Room for the scrollbar.
    paddingBlockEnd: { ":is([data-has-overflow-x])": space.s3 },
  },
  late: {
    animationName: appear,
    animationDuration: motion.med,
    animationTimingFunction: motion.easeState,
  },
});

// Diagram text is SVG, positioned by coordinates rather than text flow.
export function isMermaidDiagramText(element: Element): element is SVGTextElement {
  return (
    element instanceof SVGTextElement && element.closest('[data-slot="mermaid-stage"]') !== null
  );
}

export function MermaidBlock({ code, isWriting = false }: { code: string; isWriting?: boolean }) {
  const t = useT();
  const labels = useCodeActionLabels();
  const typography = useReadingTypography();
  const visible = useContentVisible();
  const away = useRuntimeAway();
  const fencedCode = useMemo(() => `\`\`\`mermaid\n${code}\n\`\`\``, [code]);
  // Null when the source is not a diagram that can be drawn.
  const [drawing, setDrawing] = useState<Diagram | null | undefined>(
    () => (!isWriting && typography && drawnMermaid(code, typography)) || undefined,
  );
  useEffect(() => {
    if (isWriting || !typography) return;
    let canceled = false;
    function show(next: Diagram | null) {
      // It changes the height of its row. Keep that out of the reader's
      // synchronous resize measurements.
      if (!canceled) startTransition(() => setDrawing(next));
    }
    renderMermaid(code, typography).then(show, () => show(null));
    return () => {
      canceled = true;
    };
  }, [code, isWriting, typography]);
  const id = useId();
  const svg = useMemo(
    () => drawing && copyMermaidSvg(drawing.svg, `mermaid-${id.replace(/[^A-Za-z0-9_-]/g, "_")}`),
    [drawing, id],
  );
  const size = useMemo(
    () => drawing ?? (typography && knownDiagramSize(code, typography)),
    [drawing, code, typography],
  );
  const stage = useRef<HTMLDivElement>(null);
  const sourceBody = useRef<HTMLDivElement>(null);
  const portalFocus = useRef<Element>(null);
  const retiredRoot = useRef<HTMLDivElement>(null);
  // Only a diagram the reader waited for opens up. In a reply read later it is simply there.
  const [isAwaited] = useState(isWriting);
  const isPending = drawing === undefined;
  const [isLate] = useState(!isWriting && isPending);
  // It would push what follows once the window is open.
  useStartupHold(isPending && !isAwaited && !size);
  const frameRef = useStepResize(isAwaited && !drawing ? "awaited" : "drawn", { clips: "block" });
  const presentationRef = useCallback(
    (root: HTMLDivElement | null) => {
      if (!root) return;
      frameRef.current = root;
      if (retiredRoot.current === root) retiredRoot.current = null;
      return () => {
        frameRef.current = null;
        const active = root.ownerDocument.activeElement;
        if (active && (root.contains(active) || active === portalFocus.current)) {
          retiredRoot.current = root;
        }
        portalFocus.current = null;
      };
    },
    [frameRef],
  );
  useLayoutEffect(() => {
    const root = retiredRoot.current;
    if (!root) return;
    retiredRoot.current = null;
    const target = drawing ? stage.current : sourceBody.current;
    if (
      visible &&
      !root.isConnected &&
      target?.isConnected &&
      target.ownerDocument.activeElement === target.ownerDocument.body
    ) {
      target.focus({ preventScroll: true });
    }
  }, [drawing, visible]);

  if (drawing === null) {
    return (
      <CodeArtifact ref={presentationRef} sourceBodyRef={sourceBody} lang="mermaid" code={code} />
    );
  }

  if (isAwaited && isPending) {
    return (
      <div
        ref={frameRef}
        data-markdown-copy="code-block"
        data-markdown-copy-text={fencedCode}
        {...stylex.props(artifactMargin)}
      >
        <ActivityLine
          active={!away}
          icon={iconGlyph("workflow")}
          label={t("message.mermaid.drawing")}
        />
      </div>
    );
  }

  return (
    <div
      ref={presentationRef}
      onFocusCapture={({ currentTarget, target }) => {
        // Portal events bubble through the diagram frame even though the dialog lives elsewhere.
        portalFocus.current = currentTarget.contains(target) ? null : target;
      }}
      aria-busy={isPending || undefined}
      data-markdown-copy="code-block"
      data-markdown-copy-text={fencedCode}
      {...stylex.props(artifactMargin)}
    >
      <div {...stylex.props(mb.figure, size && mb.natural(size.width), actionVisibility.host)}>
        <CodeActions
          data-markdown-copy="exclude"
          data-reveal="hover"
          code={fencedCode}
          labels={{ ...labels, copy: t("message.mermaid.copy") }}
          wrappable={false}
          className={stylex.props(mb.actions, actionVisibility.shown).className}
        >
          {drawing && (
            <FigureViewer
              label={t("markdown.diagram")}
              labels={{
                open: t("message.mermaid.enlarge"),
                close: t("common.close"),
                pan: t("message.mermaid.pan"),
                zoomOut: t("message.mermaid.zoomOut"),
                zoomIn: t("message.mermaid.zoomIn"),
                fit: t("message.mermaid.fit"),
                actualSize: t("message.media.centerActualSize"),
              }}
            >
              <ExpandedDiagram svg={drawing.svg} />
            </FigureViewer>
          )}
        </CodeActions>
        {size ? (
          <ScrollFrame
            ref={stage}
            role="img"
            aria-label={t("markdown.diagram")}
            dir="ltr"
            data-slot="mermaid-stage"
            data-focus-inset=""
            className={stylex.props(mb.stage).className}
          >
            {svg ? (
              <div {...stylex.props(isLate && mb.late)} dangerouslySetInnerHTML={{ __html: svg }} />
            ) : (
              <svg {...size} viewBox={`0 0 ${size.width} ${size.height}`} />
            )}
          </ScrollFrame>
        ) : (
          <div {...stylex.props(mb.pending)} />
        )}
      </div>
      <span className="sr-only">{t("message.mermaid.source")}</span>
      <pre className={clsx("sr-only", stylex.props(mb.sourceText).className)}>{code}</pre>
    </div>
  );
}

function ExpandedDiagram({ svg }: { svg: RenderedMermaidSvg }) {
  const t = useT();
  const id = useId().replace(/[^A-Za-z0-9_-]/g, "_");
  const displayed = useMemo(() => copyMermaidSvg(svg, `viewer-${id}`), [svg, id]);
  return (
    <div
      data-slot="mermaid-full"
      role="img"
      aria-label={t("markdown.diagram")}
      dangerouslySetInnerHTML={{ __html: displayed }}
    />
  );
}
