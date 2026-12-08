import { lazy, Suspense, useEffect } from "react";
import { useContentVisible } from "@flame/ui";
import { useAppearance } from "@/features/theme/public/appearance";
import { useMotionScale } from "@/lib/appearance";
import { useT } from "@/lib/i18n/index";
import { SkeletonText } from "@/ui/index";
import { useVisibleTextMaterial } from "@/features/chat/message/ui/messageVisibleMaterial";
import { useStreamReveal } from "./streamReveal";
const loadRenderer = () => import("@/features/chat/message/ui/markdown/MarkdownRenderer");

const MarkdownRenderer = lazy(() => loadRenderer().then((m) => ({ default: m.MarkdownRenderer })));

function PendingMarkdown() {
  const t = useT();
  useVisibleTextMaterial(false);
  return (
    <div data-surface-pending="">
      <SkeletonText label={t("common.loading")} />
    </div>
  );
}

export function MarkdownMessage({ text, streaming }: { text: string; streaming?: boolean }) {
  const visible = useContentVisible();
  const motionScale = useMotionScale();
  const mode = useAppearance((settings) => (streaming ? settings.streamReveal : null));
  const displayedText = useStreamReveal(text, visible && motionScale > 0 ? mode : null);
  return (
    <Suspense fallback={<PendingMarkdown />}>
      <MarkdownRenderer text={displayedText} />
    </Suspense>
  );
}

export function useWarmMarkdownRenderer(): void {
  useEffect(() => {
    void loadRenderer();
  }, []);
}
