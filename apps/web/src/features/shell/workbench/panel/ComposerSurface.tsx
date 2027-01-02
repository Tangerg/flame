import * as stylex from "@stylexjs/stylex";
import { memo, type Ref } from "react";
import { useComposer } from "@/features/composer/public/composer";
import { Composer } from "@/features/composer/public/ui";
import { composerRoom } from "./composerRoom.stylex";

const styles = stylex.create({
  place: {
    display: "flex",
    flexDirection: "column",
    minHeight: composerRoom.draftLeast,
    maxHeight: composerRoom.draftMost,
  },
});

export const ComposerSurface = memo(function ComposerSurface({
  initial,
  footerRef,
}: {
  initial: boolean;
  footerRef?: Ref<HTMLDivElement>;
}) {
  const key = useComposer().useDraftKey();
  return (
    <div {...stylex.props(styles.place)}>
      <Composer key={key} initial={initial} footerRef={footerRef} />
    </div>
  );
});
