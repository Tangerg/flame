import { ChevronDown } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { useCallback, useMemo, type ReactNode } from "react";
import { ButtonPrimitive } from "./button-primitive";
import { useCodeWrap } from "./code-block";
import { DiffStat } from "./diff-stat";
import { disclosureVariants } from "./disclosure.styles";
import { FileIcon } from "./file-icon";
import { useHeadingTag } from "./heading-level";
import { Skeleton } from "./skeleton";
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

const appear = stylex.keyframes({ from: { opacity: 0 } });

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
  },
  file: { flexShrink: 0, maxWidth: "100%", fontWeight: weight.medium },
  doneFile: { fontWeight: weight.regular, color: color.muted },
  // The directory gives way first and keeps its end, the part nearest the file.
  directory: {
    flexShrink: 1000,
    minWidth: 0,
    color: color.muted,
    textAlign: "left",
  },
  previous: { flexShrink: 10, minWidth: 0, color: color.muted },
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
  status: { flexShrink: 0, color: color.muted },
  // Joined to the directory by a dot of its own.
  joined: { marginInlineStart: `calc(-1 * ${space.s1})` },
  chevron: { "--disclosure-indicator": color.muted },
  loading: {
    animationName: appear,
    animationDuration: motion.med,
    animationDelay: "200ms",
    animationFillMode: "backwards",
  },
  loadingIcon: { width: 16, height: 16, borderRadius: radius.xs },
  loadingName: { height: 10, borderRadius: radius.xs },
});

const LOADING_NAMES = ["38%", "52%", "30%"];

const splitPath = (path: string) => {
  const cut = path.lastIndexOf("/");
  return {
    name: path.slice(cut + 1),
    directory: path.slice(0, Math.max(cut, 0)),
  };
};

/** Names a file, with whatever else there is to know about it. */
export function ReviewPath({ path, previous, status, done }: ReviewFile) {
  const { name, directory } = splitPath(path);
  const source = previous && splitPath(previous.path);
  return (
    <>
      <span {...stylex.props(vocab.spoken)}>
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
              {source.directory === directory ? source.name : previous.path}
            </bdi>
            <span {...stylex.props(styles.status, type.uiSm)}>→</span>
          </>
        )}
        <bdi
          dir="ltr"
          {...stylex.props(
            styles.file,
            done && styles.doneFile,
            type.uiMd,
            vocab.truncate,
          )}
        >
          {name}
        </bdi>
        {directory && (
          <span
            dir="rtl"
            {...stylex.props(styles.directory, type.uiSm, vocab.truncate)}
          >
            <bdi dir="ltr">{directory}</bdi>
          </span>
        )}
        {status && (
          <span
            {...stylex.props(
              styles.status,
              directory !== "" && styles.joined,
              type.uiSm,
            )}
          >
            {directory && "· "}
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

/** Holds the place of a review being read. A quick read never shows it. */
export function ReviewLoading({ label }: { label: string }) {
  return (
    <div role="status" {...stylex.props(styles.loading)}>
      <span {...stylex.props(vocab.spoken)}>{label}</span>
      {LOADING_NAMES.map((width) => (
        <div key={width} {...stylex.props(styles.header)}>
          <Skeleton {...stylex.props(styles.loadingIcon)} />
          <Skeleton {...stylex.props(styles.loadingName)} style={{ width }} />
        </div>
      ))}
    </div>
  );
}

/**
 * Every file of a comparison in one reading: each under a header that stays in
 * view while its lines pass and folds it away.
 */
export function ReviewBody({
  files,
  actions,
  mark,
  onCollapsedChange,
  ...source
}: Omit<
  ReviewSourceProps,
  "files" | "wrapped" | "headerHeight" | "renderHeader"
> & {
  files: readonly ReviewFile[];
  /** Commands on a file, shown on approach. */
  actions?(file: ReviewFile): ReactNode;
  /** Where the reader keeps track of a file. It stays in view once done. */
  mark?(file: ReviewFile): ReactNode;
  onCollapsedChange(path: string, collapsed: boolean): void;
}) {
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
            onCollapsedChange={onCollapsedChange}
          />
        )
      );
    },
    [byPath, actions, mark, onCollapsedChange],
  );
  return (
    <Source
      {...source}
      files={files}
      wrapped={wrapped}
      headerHeight={HEADER_HEIGHT}
      renderHeader={renderHeader}
    />
  );
}
