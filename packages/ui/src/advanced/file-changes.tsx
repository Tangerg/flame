import { PanelRight } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { useState, type ReactNode, type RefCallback } from "react";
import { controlStyles } from "../control.styles";
import { Button } from "../basic/button";
import { ButtonPrimitive } from "../basic/button-primitive";
import { CARD_SURFACE } from "../control-surface";
import { SurfaceContext } from "../surface-context";
import { DiffFileTooltip } from "./diff-files";
import { DiffStat } from "../basic/diff-stat";
import { Disclosure } from "../basic/disclosure";
import { FileRow, FileTitle, fileRow, type FileSummary } from "./file-row";
import { Icon } from "../basic/font-scale";
import { useHeadingTag } from "../heading-level";
import { useNewRowFocus } from "./more-rows";
import { ReviewCounts } from "./review";
import { color, motion, space, type, weight } from "../tokens.stylex";
import { Tooltip } from "../basic/tooltip";
import { vocab } from "../vocabulary";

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
  // Its fill ends where the fills of the rows below do.
  review: {
    marginInlineStart: "auto",
    marginInlineEnd: `calc(-1 * ${space.s2_5})`,
  },
  files: { margin: 0, padding: 0, listStyle: "none" },
  caret: {
    marginInlineStart: 0,
    width: "var(--icon-md)",
    height: "var(--icon-md)",
  },
  row: {
    "--show-file-action": {
      "@media (hover: hover)": { ":not(:hover, :has(:focus-visible))": 0 },
    },
  },
  name: { flex: 1, minWidth: 0 },
  open: {
    position: "relative",
    opacity: "var(--show-file-action, 1)",
    transitionProperty: "opacity",
    transitionDuration: motion.color,
    transitionTimingFunction: motion.easeState,
  },
  pending: { visibility: "hidden" },
});

interface FileAction {
  label: string;
  pending?: boolean;
  onOpen(origin: HTMLButtonElement): void;
}

export type ChangedFile = FileSummary &
  (
    | { onOpen?: FileAction["onOpen"]; preview?: never }
    | {
        onOpen?: never;
        preview: {
          content: ReactNode;
          defaultOpen?: boolean;
          action?: FileAction;
        };
      }
  );

export interface FileChangesProps {
  files: readonly ChangedFile[];
  title: string;
  totals?: { added: number; removed: number };
  moreLabel(count: number): string;
  lessLabel?: string;
  review?: FileAction;
}

function ChangeRow({
  file,
  ref,
}: {
  file: ChangedFile;
  ref?: RefCallback<HTMLElement>;
}) {
  const { preview } = file;
  if (!preview) return <FileRow ref={ref} file={file} onOpen={file.onOpen} />;
  const { action } = preview;
  return (
    <Disclosure defaultOpen={preview.defaultOpen}>
      <div
        {...stylex.props(
          fileRow.row,
          fileRow.action,
          fileRow.host,
          styles.row,
          type.uiMd,
        )}
      >
        <Disclosure.Heading className={stylex.props(styles.name).className}>
          <DiffFileTooltip file={file}>
            <Disclosure.Trigger
              ref={ref}
              render={<ButtonPrimitive />}
              type="button"
              className={
                stylex.props(fileRow.cover, controlStyles.cover).className
              }
            >
              <FileTitle file={file} />
            </Disclosure.Trigger>
          </DiffFileTooltip>
        </Disclosure.Heading>
        {action && (
          <Tooltip.Button
            aria-label={action.label}
            aria-description={file.path}
            data-focus-inset=""
            variant="ghost"
            size="sm"
            isIconOnly
            disabled={action.pending}
            className={
              stylex.props(styles.open, action.pending && styles.pending)
                .className
            }
            onClick={({ currentTarget }) => action.onOpen(currentTarget)}
          >
            <Icon glyph={PanelRight} size="sm" />
          </Tooltip.Button>
        )}
        <ReviewCounts {...file} />
        <Disclosure.Indicator />
      </div>
      <Disclosure.Content>{preview.content}</Disclosure.Content>
    </Disclosure>
  );
}

export function FileChanges({
  files,
  title,
  totals,
  moreLabel,
  lessLabel,
  review,
}: FileChangesProps) {
  const Tag = useHeadingTag();
  const [expanded, setExpanded] = useState(false);
  const remaining = files.length - SHOWN;
  const refFor = useNewRowFocus(files, expanded ? SHOWN : undefined);

  if (!files.length) return null;
  const list = (items: readonly ChangedFile[]) => (
    <ul role="list" aria-label={title} {...stylex.props(styles.files)}>
      {items.map((file) => (
        <li key={file.path}>
          <ChangeRow ref={refFor(file)} file={file} />
        </li>
      ))}
    </ul>
  );
  return (
    <SurfaceContext value>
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
                disabled={review.pending}
                className={
                  stylex.props(styles.review, review.pending && styles.pending)
                    .className
                }
                onClick={({ currentTarget }) => review.onOpen(currentTarget)}
              >
                {review.label}
              </Button>
            )}
          </div>
        )}
        {list(remaining > 1 ? files.slice(0, SHOWN) : files)}
        {remaining > 1 && (
          <Disclosure open={expanded} onOpenChange={setExpanded}>
            <Disclosure.Content>{list(files.slice(SHOWN))}</Disclosure.Content>
            {(!expanded || lessLabel) && (
              <Disclosure.Heading>
                <Disclosure.Trigger
                  render={<ButtonPrimitive />}
                  data-focus-inset=""
                  className={
                    stylex.props(
                      fileRow.row,
                      fileRow.action,
                      type.uiMd,
                      vocab.muted,
                    ).className
                  }
                >
                  <Disclosure.Indicator
                    className={stylex.props(styles.caret).className}
                  />
                  {expanded ? lessLabel : moreLabel(remaining)}
                </Disclosure.Trigger>
              </Disclosure.Heading>
            )}
          </Disclosure>
        )}
      </div>
    </SurfaceContext>
  );
}
