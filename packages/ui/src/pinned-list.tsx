import * as stylex from "@stylexjs/stylex";
import { layout, space, surface } from "./tokens.stylex";
import { clsx } from "clsx";
import { useRef, type ReactNode } from "react";

const styles = stylex.create({
  list: {
    display: "flex",
    flexDirection: "column",
    gap: layout.contentGap,
    minWidth: 0,
  },
  controls: {
    display: "flex",
    flexDirection: "column",
    gap: layout.controlGap,
    position: "sticky",
    insetBlockStart: 0,
    zIndex: 1,
    marginInline: `calc(-1 * ${space.s3})`,
    paddingInline: space.s3,
    paddingBlock: space.s2,
    // At rest the controls start where the content does.
    marginBlockStart: `calc(-1 * ${space.s2})`,
    backgroundColor: surface.canvas,
    backgroundImage: {
      default: null,
      ":is([data-paper-texture] *)": surface.texture,
    },
  },
  feedback: {
    display: { default: "grid", ":empty": "none" },
    gap: space.s2,
    minWidth: 0,
    maxHeight: "min(35dvh, 16rem)",
    overflowY: "auto",
    overscrollBehaviorY: "contain",
  },
});

export function PinnedList({
  controls,
  feedback,
  children,
  className,
}: {
  controls: ReactNode;
  feedback?: ReactNode;
  children: ReactNode;
  className?: string;
}) {
  const pinned = useRef<HTMLDivElement>(null);
  const listStyle = stylex.props(styles.list);

  return (
    <div
      {...listStyle}
      className={clsx(listStyle.className, className)}
      onFocusCapture={({ currentTarget, target }) => {
        const header = pinned.current;
        // Native focus can reach a row already inside the viewport but covered by the controls.
        if (
          header &&
          currentTarget.contains(target) &&
          !header.contains(target) &&
          target.getBoundingClientRect().top <
            header.getBoundingClientRect().bottom
        ) {
          target.scrollIntoView({ block: "center", inline: "nearest" });
        }
      }}
    >
      <div ref={pinned} {...stylex.props(styles.controls)}>
        {controls}
        {feedback && <div {...stylex.props(styles.feedback)}>{feedback}</div>}
      </div>
      {children}
    </div>
  );
}
