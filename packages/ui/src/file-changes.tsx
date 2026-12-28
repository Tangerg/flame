import { ChevronDown } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { useLayoutEffect, useRef, useState } from "react";
import { Button } from "./button";
import { CARD_SURFACE } from "./control-surface";
import { DiffStat } from "./diff-stat";
import { FileRow, type FileSummary } from "./file-row";
import { useHeadingTag } from "./heading-level";
import { Icon } from "./font-scale";
import { color, space, type, weight } from "./tokens.stylex";
import { vocab } from "./vocabulary";

const SHOWN = 4;

const styles = stylex.create({
  card: {
    display: "grid",
    gridTemplateColumns: "minmax(0, 1fr)",
    minWidth: 0,
    padding: space.s1_5,
  },
  head: {
    display: "flex",
    alignItems: "center",
    flexWrap: "wrap",
    columnGap: space.s2,
    paddingInline: space.s2_5,
    paddingBlockEnd: space.s1,
  },
  title: {
    margin: 0,
    fontSize: "inherit",
    fontWeight: weight.medium,
    color: color.foreground,
    overflowWrap: "anywhere",
  },
  review: {
    marginInlineStart: "auto",
    marginInlineEnd: `calc(-1 * ${space.s1})`,
  },
  files: { margin: 0, padding: 0, listStyle: "none" },
  more: { justifySelf: "start" },
});

export interface ChangedFile extends FileSummary {
  onOpen?(origin: HTMLButtonElement): void;
}

export interface FileChangesProps {
  files: readonly ChangedFile[];
  title: string;
  totals?: { added: number; removed: number };
  moreLabel(count: number): string;
  review?: { label: string; onOpen(origin: HTMLButtonElement): void };
}

export function FileChanges({
  files,
  title,
  totals,
  moreLabel,
  review,
}: FileChangesProps) {
  const Tag = useHeadingTag();
  const [expanded, setExpanded] = useState(false);
  const firstNew = useRef<HTMLLIElement>(null);
  const shown =
    expanded || files.length <= SHOWN + 1 ? files : files.slice(0, SHOWN);
  useLayoutEffect(() => {
    const row = firstNew.current;
    if (expanded && row) (row.querySelector("button") ?? row).focus();
  }, [expanded]);

  if (!files.length) return null;
  return (
    <div
      data-slot="file-changes"
      {...stylex.props(CARD_SURFACE.face, styles.card, type.uiMd)}
    >
      {files.length > 1 && (
        <div {...stylex.props(styles.head)}>
          <Tag {...stylex.props(styles.title)}>{title}</Tag>
          {totals && <DiffStat {...totals} styles={type.uiSm} />}
          {review && (
            <Button
              variant="ghost"
              size="sm"
              className={stylex.props(styles.review).className}
              onClick={({ currentTarget }) => review.onOpen(currentTarget)}
            >
              {review.label}
            </Button>
          )}
        </div>
      )}
      <ul role="list" aria-label={title} {...stylex.props(styles.files)}>
        {shown.map((file, index) => (
          <li
            key={file.path}
            ref={index === SHOWN ? firstNew : undefined}
            tabIndex={index === SHOWN && !file.onOpen ? -1 : undefined}
          >
            <FileRow file={file} onOpen={file.onOpen} />
          </li>
        ))}
      </ul>
      {shown.length < files.length && (
        <Button
          variant="ghost"
          size="sm"
          className={stylex.props(styles.more, vocab.muted).className}
          onClick={() => setExpanded(true)}
        >
          {moreLabel(files.length - shown.length)}
          <Icon glyph={ChevronDown} size="xs" />
        </Button>
      )}
    </div>
  );
}
