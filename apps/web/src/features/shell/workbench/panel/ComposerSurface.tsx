import * as stylex from "@stylexjs/stylex";
import { memo, type Ref } from "react";
import { useComposer } from "@/features/composer/public/composer";
import { Composer } from "@/features/composer/public/ui";

const styles = stylex.create({
  // A long draft scrolls before the rest of the column gives way, down to the height of a short one.
  place: {
    display: "flex",
    flexDirection: "column",
    minHeight:
      "max(0px, min(var(--composer-resting-height), var(--composer-available-height)) - var(--composer-floor-padding))",
    maxHeight: "max(0px, var(--composer-draft-height-limit) - var(--composer-floor-padding))",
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
