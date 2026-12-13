import { useComposer } from "@/features/composer/public/composer";
import { memo, type Ref } from "react";
import { Composer } from "@/features/composer/public/ui";
export const ComposerSurface = memo(function ComposerSurface({
  initial,
  footerRef,
}: {
  initial: boolean;
  footerRef?: Ref<HTMLDivElement>;
}) {
  const key = useComposer().useDraftKey();
  return <Composer key={key} initial={initial} footerRef={footerRef} />;
});
