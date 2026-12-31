import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import { useRef, type ReactNode } from "react";
import { Announcement } from "../basic/announcement";
import { Button } from "../basic/button";
import { EmptyState } from "../basic/empty-state";
import type { IconGlyph } from "../basic/font-scale";
import { FilterBar, type FilterBarProps } from "./filter-bar";
import { useSharedRef } from "../shared-ref";
import { layout, room, space, surface } from "../tokens.stylex";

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
    backgroundColor: room.ground,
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

export interface SearchListProps extends Pick<
  FilterBarProps,
  "label" | "search" | "actions"
> {
  feedback?: ReactNode;
  empty?: false | { icon: IconGlyph; title: string };
  children: ReactNode;
  className?: string;
}

export function SearchList({
  label,
  search,
  actions,
  feedback,
  empty,
  children,
  className,
}: SearchListProps) {
  const pinned = useRef<HTMLDivElement>(null);
  const field = useRef<HTMLInputElement>(null);
  const ref = useSharedRef(field, search.ref);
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
        <FilterBar
          label={label}
          search={{ ...search, ref }}
          actions={actions}
        />
        {feedback && <div {...stylex.props(styles.feedback)}>{feedback}</div>}
      </div>
      {children}
      <Announcement>{empty && empty.title}</Announcement>
      {empty && (
        <EmptyState
          icon={empty.icon}
          title={empty.title}
          action={
            !!search.value.trim() && (
              <Button
                variant="tertiary"
                size="sm"
                disabled={search.disabled}
                onClick={() => {
                  search.onValueChange("");
                  field.current?.focus();
                }}
              >
                {search.clearLabel}
              </Button>
            )
          }
        />
      )}
    </div>
  );
}
