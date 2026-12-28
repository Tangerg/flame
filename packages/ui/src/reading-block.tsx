import * as stylex from "@stylexjs/stylex";
import type { ReactNode, Ref } from "react";
import { selectAllInReader } from "./reader-selection";
import { RecordBody } from "./records";
import { ScrollFrame } from "./scroll-frame";
import { space } from "./tokens.stylex";
import { vocab } from "./vocabulary";

const styles = stylex.create({
  body: { minWidth: 0, overscrollBehaviorX: "contain" },
  text: { paddingInlineStart: space.s1, paddingInlineEnd: space.s3 },
});

export interface ReadingBlockProps {
  label: string;
  children: ReactNode;
  focusMode?: "overflow" | "always";
  ref?: Ref<HTMLDivElement>;
  styles?: stylex.StyleXArray<stylex.StyleXStyles | null | false>;
}

export function ReadingBlock({
  label,
  children,
  focusMode = "overflow",
  ref,
  styles: extra,
}: ReadingBlockProps) {
  const text = typeof children === "string";
  const always = focusMode === "always";
  return (
    <ScrollFrame
      ref={ref}
      data-slot="reading-block"
      {...stylex.props(
        vocab.previewHeight,
        styles.body,
        text && styles.text,
        extra,
      )}
      render={(props, state) => {
        const reading = always || state.hasOverflowX || state.hasOverflowY;
        return (
          <div
            {...props}
            tabIndex={reading ? 0 : -1}
            role={reading ? "region" : undefined}
            aria-label={reading ? label : undefined}
          />
        );
      }}
      onKeyDown={(event) => {
        if (event.target === event.currentTarget) selectAllInReader(event);
      }}
    >
      {text ? <RecordBody>{children}</RecordBody> : children}
    </ScrollFrame>
  );
}
