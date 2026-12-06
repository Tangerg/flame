import { useComposer } from "@/features/composer/public/composer";
import { memo, type ReactNode, type Ref } from "react";
import { Composer } from "@/features/composer/public/ui";
export const ComposerSurface = memo(function ComposerSurface({
  contextControl,
  footerRef,
}: {
  contextControl?: ReactNode;
  footerRef?: Ref<HTMLDivElement>;
}) {
  const key = useComposer().useDraftKey();
  return <Composer key={key} contextControl={contextControl} footerRef={footerRef} />;
});
