import * as stylex from "@stylexjs/stylex";
import { Fragment, type Ref } from "react";
import { clsx } from "clsx";
import { splitFilePath } from "@/lib/path";
import { vocab } from "@flame/ui";
import { color } from "@flame/ui/tokens.stylex";
const styles = stylex.create({
  root: { display: "flex", minWidth: 0, alignItems: "baseline" },
  wrapped: { minWidth: 0, whiteSpace: "pre-wrap", overflowWrap: "anywhere" },
  directoryInk: { color: color.foregroundFaint },
  directory: {
    minWidth: 0,
    maxWidth: "max-content",
    flex: 1,
    textAlign: "left",
  },
  separator: { flexShrink: 0 },
  filename: {
    minWidth: 0,
    flexShrink: 1,
  },
});

export function compactFilePathOverflows(trigger: Element): boolean {
  return [...trigger.querySelectorAll("[data-file-path-segment]")].some(
    (segment) => segment.scrollWidth > segment.clientWidth,
  );
}

export function FilePath({
  ref,
  path,
  className,
  wrap = false,
  nativeTitle = true,
}: {
  ref?: Ref<HTMLSpanElement>;
  path: string;
  className?: string;
  wrap?: boolean;
  nativeTitle?: boolean;
}) {
  const title = nativeTitle ? path : undefined;
  if (wrap) {
    const segments = path.split("/");
    const filename = segments.pop();
    return (
      <span
        ref={ref}
        dir="ltr"
        className={clsx(stylex.props(styles.wrapped).className, className)}
        title={title}
      >
        {segments.length > 0 && (
          <span {...stylex.props(styles.directoryInk)}>
            {segments.map((segment, index) => (
              <Fragment key={index}>
                {segment}/<wbr />
              </Fragment>
            ))}
          </span>
        )}
        {filename}
      </span>
    );
  }

  const { directory, name } = splitFilePath(path);
  const hasDirectorySeparator = path.includes("/");
  const root = stylex.props(styles.root);

  return (
    <span ref={ref} {...root} className={clsx(root.className, className)} title={title}>
      {directory !== "" && (
        <span
          dir="rtl"
          data-file-path-segment=""
          {...stylex.props(styles.directory, styles.directoryInk, vocab.truncate)}
        >
          <span dir="ltr">{directory}</span>
        </span>
      )}
      {hasDirectorySeparator && (
        <span {...stylex.props(styles.separator, styles.directoryInk)}>/</span>
      )}
      <span data-file-path-segment="" {...stylex.props(styles.filename, vocab.truncate)}>
        {name}
      </span>
    </span>
  );
}
