import { useComposer } from "@/features/composer/public/composer";
import { memo, type ReactNode, type Ref } from "react";
import { Composer } from "@/features/composer/public/ui";
import { useSelectedModel } from "@/features/composer/public/selectedModel";
export const ComposerSurface = memo(function ComposerSurface({
  contextControl,
  footerRef,
}: {
  contextControl?: ReactNode;
  footerRef?: Ref<HTMLDivElement>;
}) {
  const key = useComposer().useDraftKey();
  const acceptsImages = useSelectedModel()?.acceptsInput("image") ?? false;
  return (
    <Composer
      key={key}
      acceptsImages={acceptsImages}
      contextControl={contextControl}
      footerRef={footerRef}
    />
  );
});
