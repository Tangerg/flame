import { ChevronDown } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { useCallback, useMemo, type ReactNode } from "react";
import { ButtonPrimitive } from "./button-primitive";
import { useCodeWrap } from "./code-block";
import { DiffFileTooltip } from "./diff-files";
import { DiffStat } from "./diff-stat";
import { disclosureVariants } from "./disclosure.styles";
import { FileIcon } from "./file-icon";
import { splitPath } from "./file-name";
import { useHeadingTag } from "./heading-level";
import type { ReviewView } from "./review-view";
import { Skeleton, SkeletonGroup } from "./skeleton";
import {
  useReviewSource,
  type ReviewSourceFile,
  type ReviewSourceProps,
} from "./source-renderers";
import {
  color,
  font,
  layout,
  leading,
  motion,
  radius,
  space,
  surface,
  type,
  weight,
} from "./tokens.stylex";
import { vocab } from "./vocabulary";

const HEADER_HEIGHT = 40;

export interface ReviewFile extends ReviewSourceFile {
  /** What happened to the file, when its line counts do not already say it. */
  status?: string;
  added?: number;
  removed?: number;
  /** Where a renamed file came from. */
  previous?: { path: string; label: string };
  /** The reader is finished with it. */
  done?: boolean;
}

const styles = stylex.create({
  viewport: {
    display: "flex",
    flexDirection: "column",
    flex: 1,
    minWidth: 0,
    minHeight: 0,
  },
  header: {
    "--review-approach": {
      "@media (hover: hover)": {
        ":not(:hover, :has(:focus-visible))": 0,
      },
    },
    position: "relative",
    isolation: "isolate",
    display: "flex",
    alignItems: "center",
    gap: space.s2,
    boxSizing: "border-box",
    height: HEADER_HEIGHT,
    paddingInline: layout.edgeGutter,
    color: color.foreground,
    backgroundColor: surface.canvas,
    backgroundImage: {
      default: null,
      ":is([data-paper-texture] *)": surface.texture,
    },
    fontFamily: font.sans,
    lineHeight: leading.snug,
    userSelect: "none",
  },
  // The fill bleeds past the text edge like the fill of a list row.
  foldable: {
    "--review-fill": {
      default: "transparent",
      ":hover": { default: null, "@media (hover: hover)": surface.hover },
    },
    "::before": {
      content: '""',
      position: "absolute",
      zIndex: -1,
      insetBlock: space.s0_5,
      insetInline: `calc(${layout.edgeGutter} - ${space.s3})`,
      borderRadius: radius.row,
      backgroundColor: "var(--review-fill)",
      transitionProperty: "background-color",
      transitionDuration: motion.color,
      transitionTimingFunction: motion.easeState,
    },
  },
  heading: {
    display: "flex",
    flex: 1,
    minWidth: 0,
    margin: 0,
    fontSize: "inherit",
    fontWeight: weight.regular,
  },
  name: {
    display: "flex",
    alignItems: "center",
    gap: space.s2,
    flex: 1,
    minWidth: 0,
    padding: 0,
    borderWidth: 0,
    color: "inherit",
    backgroundColor: "transparent",
    font: "inherit",
    textAlign: "start",
  },
  // The whole header folds its file; its other controls lie above this.
  fold: {
    "--review-ring": {
      default: "none",
      ":focus-visible": "var(--focus-ring)",
    },
    outline: "none",
    "::after": {
      content: '""',
      position: "absolute",
      insetBlock: space.s0_5,
      insetInline: `calc(${layout.edgeGutter} - ${space.s3})`,
      borderRadius: radius.row,
      outline: "var(--review-ring)",
      outlineOffset: "var(--focus-inset-offset)",
    },
  },
  icon: { flexShrink: 0, color: color.muted },
  path: {
    display: "flex",
    alignItems: "baseline",
    gap: space.s2,
    flex: 1,
    minWidth: 0,
    overflow: "hidden",
  },
  file: { minWidth: 0, fontWeight: weight.medium },
  doneFile: { fontWeight: weight.regular, color: color.muted },
  // The folder gives way first and keeps its end, the part nearest the file.
  folder: {
    flexShrink: 1000,
    minWidth: 0,
    color: color.muted,
    textAlign: "left",
  },
  previous: { flexShrink: 10, minWidth: 0, color: color.muted },
  renamed: { flexShrink: 1 },
  // Two names take precedence over a fragment of their shared folder.
  sharedFolder: { flex: 1, containerType: "inline-size" },
  sharedFolderText: {
    display: { default: "inline", "@container (width < 3.5rem)": "none" },
  },
  // Until approached they leave their room to the path.
  tools: {
    position: "relative",
    display: "flex",
    alignItems: "center",
    flexShrink: 0,
    maxWidth: "calc(var(--review-approach, 1) * 8rem)",
    marginInlineStart: `calc((var(--review-approach, 1) - 1) * ${space.s2})`,
    opacity: "var(--review-approach, 1)",
    transitionProperty: "opacity",
    transitionDuration: motion.fast,
    transitionTimingFunction: motion.easeState,
  },
  held: { maxWidth: "none", marginInlineStart: 0, opacity: 1 },
  status: { flexShrink: 0, maxWidth: "50%", color: color.muted },
  // Joined to the folder by a dot of its own.
  joined: { marginInlineStart: `calc(-1 * ${space.s1})` },
  chevron: { "--disclosure-indicator": color.muted },
  loadingIcon: { width: 16, height: 16, borderRadius: radius.xs },
  loadingName: { height: 10, borderRadius: radius.xs },
});

const LOADING_NAMES = ["38%", "52%", "30%"];

/** Names a file, with whatever else there is to know about it. */
export function ReviewPath({ path, previous, status, done }: ReviewFile) {
  const { name, folder } = splitPath(path);
  const source = previous && splitPath(previous.path);
  const sameFolder = source?.folder === folder;
  return (
    <>
      <span className="sr-only">
        <bdi dir="ltr">{path}</bdi>
        {previous && (
          <>
            {" "}
            {previous.label} <bdi dir="ltr">{previous.path}</bdi>
          </>
        )}{" "}
        {status}
      </span>
      <span aria-hidden="true" {...stylex.props(styles.path)}>
        {source && (
          <>
            <bdi
              dir="ltr"
              {...stylex.props(styles.previous, type.uiSm, vocab.truncate)}
            >
              {sameFolder ? source.name : previous.path}
            </bdi>
            <span {...stylex.props(styles.status, type.uiSm)}>→</span>
          </>
        )}
        <bdi
          dir="ltr"
          data-file-path-part=""
          {...stylex.props(
            styles.file,
            source && styles.renamed,
            done && styles.doneFile,
            type.uiMd,
            vocab.truncate,
          )}
        >
          {name}
        </bdi>
        {folder && (
          <span
            dir="rtl"
            data-file-path-part=""
            {...stylex.props(
              styles.folder,
              sameFolder && styles.sharedFolder,
              type.uiSm,
              vocab.truncate,
            )}
          >
            <bdi
              dir="ltr"
              {...stylex.props(sameFolder && styles.sharedFolderText)}
            >
              {folder}
            </bdi>
          </span>
        )}
        {status && (
          <span
            {...stylex.props(
              styles.status,
              folder !== "" && styles.joined,
              vocab.truncate,
              type.uiSm,
            )}
          >
            {folder && "· "}
            {status}
          </span>
        )}
      </span>
    </>
  );
}

/** How much of a file changed. A file whose lines all stayed has nothing to count. */
export function ReviewCounts({ added, removed }: ReviewFile) {
  return added || removed ? (
    <DiffStat added={added} removed={removed} styles={type.uiSm} />
  ) : null;
}

function ReviewFileHeader({
  file,
  actions,
  mark,
  onCollapsedChange,
}: {
  file: ReviewFile;
  actions?: ReactNode;
  mark?: ReactNode;
  onCollapsedChange(path: string, collapsed: boolean): void;
}) {
  const Tag = useHeadingTag();
  const { path, patch, collapsed = false, done } = file;
  const foldable = patch !== undefined;
  const label = (
    <>
      <FileIcon path={path} size="md" {...stylex.props(styles.icon)} />
      <ReviewPath {...file} />
    </>
  );
  return (
    <div
      data-slot="review-file"
      {...stylex.props(styles.header, foldable && styles.foldable, type.uiMd)}
    >
      <Tag {...stylex.props(styles.heading)}>
        <DiffFileTooltip file={file}>
          {foldable ? (
            <ButtonPrimitive
              aria-expanded={!collapsed}
              onClick={() => onCollapsedChange(path, !collapsed)}
              {...stylex.props(styles.name, styles.fold)}
            >
              {label}
            </ButtonPrimitive>
          ) : (
            <span {...stylex.props(styles.name)}>{label}</span>
          )}
        </DiffFileTooltip>
      </Tag>
      {actions && <span {...stylex.props(styles.tools)}>{actions}</span>}
      {mark && (
        <span {...stylex.props(styles.tools, done && styles.held)}>{mark}</span>
      )}
      <ReviewCounts {...file} />
      <ChevronDown
        aria-hidden="true"
        visibility={foldable ? undefined : "hidden"}
        className={`${disclosureVariants().indicator(!collapsed)} ${stylex.props(styles.chevron).className}`}
      />
    </div>
  );
}

/** Holds the place of a review being read. */
export function ReviewLoading({ label }: { label: string }) {
  return (
    <SkeletonGroup label={label}>
      {LOADING_NAMES.map((width) => (
        <div key={width} {...stylex.props(styles.header)}>
          <Skeleton {...stylex.props(styles.loadingIcon)} />
          <Skeleton {...stylex.props(styles.loadingName)} style={{ width }} />
        </div>
      ))}
    </SkeletonGroup>
  );
}

/**
 * Every file of a comparison in one reading: each under a header that stays in
 * view while its lines pass and folds it away.
 */
export function ReviewBody({
  files: sourceFiles,
  view,
  actions,
  mark,
  ...source
}: Omit<
  ReviewSourceProps,
  | "ref"
  | "layout"
  | "position"
  | "files"
  | "wrapped"
  | "headerHeight"
  | "renderHeader"
> & {
  view: ReviewView;
  files: readonly ReviewFile[];
  /** Commands on a file, shown on approach. */
  actions?(file: ReviewFile): ReactNode;
  /** Where the reader keeps track of a file. It stays in view once done. */
  mark?(file: ReviewFile): ReactNode;
}) {
  const { fold, isCollapsed } = view;
  const files = useMemo(
    () =>
      sourceFiles.map((file) => ({ ...file, collapsed: isCollapsed(file) })),
    [sourceFiles, isCollapsed],
  );
  const wrapped = useCodeWrap();
  const Source = useReviewSource();
  const byPath = useMemo(
    () => new Map(files.map((file) => [file.path, file])),
    [files],
  );
  const renderHeader = useCallback(
    (path: string) => {
      const file = byPath.get(path);
      return (
        file && (
          <ReviewFileHeader
            file={file}
            actions={actions?.(file)}
            mark={mark?.(file)}
            onCollapsedChange={fold}
          />
        )
      );
    },
    [byPath, actions, mark, fold],
  );
  return (
    <div ref={view.measure} {...stylex.props(styles.viewport)}>
      <Source
        {...source}
        ref={view.attach}
        position={view.position.current}
        layout={view.split ? "split" : "unified"}
        files={files}
        wrapped={wrapped}
        headerHeight={HEADER_HEIGHT}
        renderHeader={renderHeader}
      />
    </div>
  );
}
