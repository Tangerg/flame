import { useComposer } from "@/features/composer/public/composer";
import { memo, type Ref } from "react";
import { Composer } from "@/features/composer/public/ui";
import { useSelectedModel } from "@/features/composer/public/selectedModel";
export const ComposerSurface = memo(function ComposerSurface({
  footerRef,
}: {
  footerRef?: Ref<HTMLDivElement>;
}) {
  const key = useComposer().useDraftKey();
  const acceptsImages = useSelectedModel()?.acceptsInput("image") ?? false;
  return <Composer key={key} acceptsImages={acceptsImages} footerRef={footerRef} />;
});
