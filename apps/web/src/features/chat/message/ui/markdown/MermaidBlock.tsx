import { iconGlyph } from "@/ui/icons/index";
import * as stylex from "@stylexjs/stylex";
import {
  startTransition,
  useCallback,
  useEffect,
  useEffectEvent,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { useDebouncedValue } from "@tanstack/react-pacer";
import {
  LightboxDialog,
  CodeCaption,
  CodeFrame,
  Icon,
  ScrollFrame,
  Tooltip,
  useContentVisible,
} from "@flame/ui";
import { CodeArtifact } from "@/ui/index";
import { useCodeActionLabels } from "@/ui/atoms/codeActionLabels";
import { measureMermaidRender } from "@/lib/metrics";
import { useReadingTypography, type ReadingTypography } from "@/lib/appearance";
import { useT } from "@/lib/i18n/index";
import { clsx } from "clsx";
import { motion, radius, space, surface } from "@flame/ui/tokens.stylex";
import { artifactFrame } from "@/ui/atoms/artifact-frame";
import { useStepResize } from "@/ui/atoms/use-step-resize";
import { MermaidViewer } from "@/features/chat/message/ui/markdown/MermaidViewer";
import {
  renderMermaid,
  type RenderedMermaidSvg,
} from "@/features/chat/message/ui/markdown/mermaid";
const mb = stylex.create({
  sourceText: { whiteSpace: "pre-wrap" },
  loading: {
    position: "relative",
    display: "grid",
    height: space.s24,
    width: "100%",
    placeItems: "center",
    overflow: "hidden",
  },
  // Keep the scroll port at its natural size while the frame opens, or a
  // short diagram briefly gets a vertical scrollbar.
  frame: { display: "block" },
  // A tall diagram scrolls within its block like code, so the reply after it stays near.
  stage: { maxHeight: "min(36rem, 70dvh)", overscrollBehavior: "contain auto" },
  // Pele already includes a gutter on both sides of its view box.
  canvas: { paddingBlockStart: space.s1, paddingBlockEnd: space.s4 },
  viewerShell: {
    width: "min(92vw, 1400px)",
    height: "min(85dvh, 900px)",
    maxWidth: "none",
    maxHeight: "none",
    padding: 0,
    overflow: "hidden",
  },
  pulse: {
    height: space.s8,
    width: space.s8,
    borderRadius: radius.card,
    backgroundColor: surface.defaultHover,
    animation: motion.breathe,
  },
});

interface Props {
  code: string;
}

type MermaidRenderResult = { status: "error" } | { status: "rendered"; svg: RenderedMermaidSvg };

// Diagram text is SVG, positioned by coordinates rather than text flow.
export function isMermaidDiagramText(element: Element): element is SVGTextElement {
  return (
    element instanceof SVGTextElement && element.closest('[data-slot="mermaid-stage"]') !== null
  );
}

export function MermaidBlock({ code }: Props) {
  const t = useT();
  const labels = useCodeActionLabels();
  const typography = useReadingTypography();
  const visible = useContentVisible();
  const fencedCode = useMemo(() => `\`\`\`mermaid\n${code}\n\`\`\``, [code]);

  const idPrefix = `mermaid-${useId().replace(/[^A-Za-z0-9_-]/g, "_")}`;
  const [debouncedCode] = useDebouncedValue(code, { wait: 300 });
  const isSettling = code !== debouncedCode;

  const [rendered, setRendered] = useState<MermaidRenderResult | null>(null);
  const [zoomed, setZoomed] = useState(false);
  const acceptRender = useEffectEvent(
    (requested: string, typesetting: ReadingTypography, result: MermaidRenderResult) => {
      if (requested !== code || requested !== debouncedCode || typesetting !== typography) return;
      // Replacing the placeholder changes the row height. Keep it out of
      // the reader's synchronous resize measurements.
      startTransition(() => {
        setRendered(result);
        if (result.status === "error") setZoomed(false);
      });
    },
  );
  useEffect(() => {
    if (isSettling || !typography) return;
    let canceled = false;
    void Promise.resolve().then(async () => {
      let result: MermaidRenderResult;
      try {
        const start = performance.now();
        const svg = await renderMermaid(debouncedCode, idPrefix, typography);
        measureMermaidRender(performance.now() - start);
        result = { status: "rendered", svg };
      } catch {
        result = { status: "error" };
      }
      if (!canceled) acceptRender(debouncedCode, typography, result);
    });
    return () => {
      canceled = true;
    };
  }, [debouncedCode, isSettling, idPrefix, typography]);
  const stage = useRef<HTMLDivElement>(null);
  const sourceBody = useRef<HTMLDivElement>(null);
  const portalFocus = useRef<Element>(null);
  const retiredRoot = useRef<HTMLDivElement>(null);
  const frameRef = useStepResize(rendered?.status ?? "loading");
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
    const target = rendered?.status === "rendered" ? stage.current : sourceBody.current;
    if (
      visible &&
      !root.isConnected &&
      target?.isConnected &&
      target.ownerDocument.activeElement === target.ownerDocument.body
    ) {
      target.focus({ preventScroll: true });
    }
  }, [rendered, visible]);

  if (rendered?.status === "rendered") {
    const svg = rendered.svg;
    return (
      <CodeFrame
        ref={presentationRef}
        onFocusCapture={({ currentTarget, target }) => {
          // Portal events bubble through the diagram frame even though the dialog lives elsewhere.
          portalFocus.current = currentTarget.contains(target) ? null : target;
        }}
        styles={[artifactFrame.frame, mb.frame]}
        data-markdown-copy="code-block"
        data-markdown-copy-text={fencedCode}
        data-wide-markdown-block="true"
      >
        <CodeCaption
          data-markdown-copy="exclude"
          language="mermaid"
          code={fencedCode}
          labels={{ ...labels, copy: t("message.mermaid.copy") }}
          wrappable={false}
        >
          <LightboxDialog
            open={zoomed}
            onOpenChange={setZoomed}
            title={t("markdown.diagram")}
            styles={mb.viewerShell}
            trigger={
              <Tooltip.Button
                aria-label={t("message.mermaid.enlarge")}
                aria-haspopup="dialog"
                variant="ghost"
                isIconOnly
                size="sm"
              >
                <Icon glyph={iconGlyph("maximize")} />
              </Tooltip.Button>
            }
          >
            <MermaidViewer svg={svg} onClose={() => setZoomed(false)} />
          </LightboxDialog>
        </CodeCaption>
        <ScrollFrame
          ref={stage}
          role="img"
          aria-label={t("markdown.diagram")}
          dir="ltr"
          data-slot="mermaid-stage"
          data-focus-inset=""
          className={stylex.props(mb.stage).className}
        >
          <div {...stylex.props(mb.canvas)} dangerouslySetInnerHTML={{ __html: svg }} />
        </ScrollFrame>
        <span className="sr-only">{t("message.mermaid.source")}</span>
        <pre className={clsx("sr-only", stylex.props(mb.sourceText).className)}>{code}</pre>
      </CodeFrame>
    );
  }

  if (!rendered) {
    return (
      <div
        ref={frameRef}
        role="status"
        aria-label={t("message.mermaid.loading")}
        {...stylex.props(artifactFrame.frame, mb.loading)}
      >
        <span aria-hidden="true" {...stylex.props(mb.pulse)} />
      </div>
    );
  }

  return (
    <CodeArtifact ref={presentationRef} sourceBodyRef={sourceBody} lang="mermaid" code={code} />
  );
}
