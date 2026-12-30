import * as stylex from "@stylexjs/stylex";
import type { ComponentProps } from "react";
import { FileIcon } from "./file-icon";
import { color, space, weight } from "../tokens.stylex";
import { vocab } from "../vocabulary";

const NARROW = "@container files (width < 17rem)";

export const fileNameFrame = stylex.create({
  container: {
    display: "flex",
    flex: "1 1 0",
    minWidth: 0,
    containerName: "files",
    containerType: "inline-size",
  },
});

const styles = stylex.create({
  result: {
    alignItems: "flex-start",
    gap: space.s1_5,
  },
  root: {
    display: "flex",
    flex: 1,
    flexDirection: { default: "row", [NARROW]: "column" },
    alignItems: { default: "baseline", [NARROW]: "stretch" },
    columnGap: space.s2,
    minWidth: 0,
  },
  name: { flexShrink: 0, maxWidth: "100%" },
  folder: {
    minWidth: 0,
    color: color.muted,
    fontSize: "0.925em",
    fontWeight: weight.regular,
    textAlign: "left",
  },
});

export function splitPath(path: string) {
  const cut = path.lastIndexOf("/");
  return { name: path.slice(cut + 1), folder: path.slice(0, Math.max(0, cut)) };
}

/**
 * Names a file, then says where it is. The folder gives way first and keeps its
 * end, the part nearest the file. A narrow `files` container puts it below.
 */
export function FileName({
  path,
  directory,
}: {
  path: string;
  directory?: string;
}) {
  const { name, folder } = splitPath(path);
  const location = directory ?? folder;
  return (
    <span dir="ltr" {...stylex.props(styles.root)}>
      <span className="sr-only">{path}</span>
      <bdi
        data-file-path-part=""
        aria-hidden="true"
        dir="ltr"
        {...stylex.props(styles.name, vocab.truncate)}
      >
        {name}
      </bdi>
      {location && (
        <span
          data-file-path-part=""
          aria-hidden="true"
          dir="rtl"
          {...stylex.props(styles.folder, vocab.truncate)}
        >
          <bdi dir="ltr">{location}</bdi>
        </span>
      )}
    </span>
  );
}

export function FileResult({
  path,
  type,
}: Pick<ComponentProps<typeof FileIcon>, "path" | "type">) {
  return (
    <span
      title={path}
      {...stylex.props(fileNameFrame.container, styles.result)}
    >
      <span {...stylex.props(vocab.firstLine)}>
        <FileIcon path={path} type={type} />
      </span>
      <FileName path={path} />
    </span>
  );
}
