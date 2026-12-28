import * as stylex from "@stylexjs/stylex";
import { Button } from "./button";
import { CARD_SURFACE } from "./control-surface";
import { DiffStat } from "./diff-stat";
import { FileRow, type FileSummary } from "./file-row";
import { useHeadingTag } from "./heading-level";
import { useMoreRows } from "./more-rows";
import { color, space, type, weight } from "./tokens.stylex";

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
  const { rows, refFor, more } = useMoreRows(files, {
    initial: files.length === SHOWN + 1 ? files.length : SHOWN,
    label: moreLabel,
  });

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
        {rows.map((file) => (
          <li key={file.path}>
            <FileRow ref={refFor(file)} file={file} onOpen={file.onOpen} />
          </li>
        ))}
      </ul>
      {more}
    </div>
  );
}
