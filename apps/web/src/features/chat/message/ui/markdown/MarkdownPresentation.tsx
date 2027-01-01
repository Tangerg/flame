import * as stylex from "@stylexjs/stylex";
import {
  createContext,
  use,
  useEffect,
  useMemo,
  useState,
  type ComponentProps,
  type PropsWithChildren,
} from "react";
import { X } from "@flame/icons/react";
import { NoticeTray, SkeletonText } from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import { deferred, Waiting } from "@/ui/deferred";
import { useVisibleTextMaterial } from "../messageVisibleMaterial";
import { MarkdownProse } from "./MarkdownProse";

const styles = stylex.create({ literal: { whiteSpace: "pre-wrap" } });
const MarkdownRenderer = deferred(() =>
  import("./MarkdownRenderer").then((m) => m.MarkdownRenderer),
);

// WebKit can cache a rejected module even across a window reload. Give the
// explicit retry its own entry while sharing the parser and its dependencies.
const [retryRenderer] = Object.values(
  import.meta.glob<typeof import("./MarkdownRenderer").MarkdownRenderer>("./MarkdownRenderer.tsx", {
    import: "MarkdownRenderer",
    query: "?retry",
  }),
);

type Presentation = "loading" | "formatted" | "plain" | "retrying" | "unavailable";
const MarkdownContext = createContext<{ mode: Presentation; retry(): void } | null>(null);

// Loading fails once for the whole conversation. Keep the text selectable
// across retries, including any messages arriving in the meantime.
export function MarkdownProvider({ children }: PropsWithChildren) {
  const [mode, setMode] = useState<Presentation>(() =>
    MarkdownRenderer.loaded() ? "formatted" : "loading",
  );
  useEffect(() => {
    if (mode !== "loading" && mode !== "retrying") return;
    let current = true;
    void MarkdownRenderer.request(mode === "retrying" ? retryRenderer : undefined).then(
      () => {
        if (current) setMode("formatted");
      },
      (error: unknown) => {
        if (!current) return;
        console.error("[markdown-load]", error);
        setMode(mode === "loading" ? "plain" : "unavailable");
      },
    );
    return () => {
      current = false;
    };
  }, [mode]);
  const state = useMemo(() => ({ mode, retry: () => setMode("retrying") }), [mode]);
  return <MarkdownContext value={state}>{children}</MarkdownContext>;
}

export function useMarkdownPending() {
  return use(MarkdownContext)?.mode === "loading";
}

export function MarkdownNotice({ active, onFocusExit }: { active: boolean; onFocusExit(): void }) {
  const t = useT();
  const rendering = use(MarkdownContext);
  const [dismissed, dismiss] = useState(false);
  const mode = rendering?.mode;
  const unavailable = mode === "unavailable";
  return (
    <NoticeTray.Item
      shown={active && !dismissed && (mode === "plain" || mode === "retrying" || unavailable)}
      status="warning"
      onFocusExit={onFocusExit}
      action={
        unavailable
          ? {
              label: t("common.close"),
              icon: X,
              onClick: () => dismiss(true),
            }
          : {
              label: t("common.retry"),
              onClick: () => rendering?.retry(),
              isPending: mode === "retrying",
            }
      }
    >
      {unavailable ? t("message.markdown.unavailable") : t("message.markdown.plain")}
    </NoticeTray.Item>
  );
}

function PlainMarkdown({ view, scale, pending }: ComponentProps<typeof MarkdownRenderer>) {
  useVisibleTextMaterial(!pending);
  return (
    <MarkdownProse text={view.text} scale={scale} pending={pending}>
      <p {...stylex.props(styles.literal)}>{view.text}</p>
    </MarkdownProse>
  );
}

function PendingMarkdown() {
  const t = useT();
  useVisibleTextMaterial(false);
  return (
    <div data-surface-pending="">
      <SkeletonText label={t("common.loading")} />
    </div>
  );
}

export function MarkdownBody(props: ComponentProps<typeof MarkdownRenderer>) {
  const mode = use(MarkdownContext)?.mode;
  if (mode === "loading") return <PendingMarkdown />;
  if (mode && mode !== "formatted") return <PlainMarkdown {...props} />;
  return (
    <Waiting value={<PendingMarkdown />}>
      <MarkdownRenderer {...props} />
    </Waiting>
  );
}
