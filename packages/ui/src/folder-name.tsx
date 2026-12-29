import * as stylex from "@stylexjs/stylex";
import { vocab } from "./vocabulary";
import { color, space, type } from "./tokens.stylex";
import { splitPath } from "./file-name";

const styles = stylex.create({
  line: {
    display: "flex",
    alignItems: "baseline",
    minInlineSize: 0,
    gap: space.s1_5,
  },
  qualifiedName: { flexShrink: 0, maxInlineSize: "60%" },
  directory: { display: "flex", minInlineSize: 0, color: color.muted },
  distinguishingDirectory: {
    flexShrink: 0,
    maxInlineSize: "100%",
    textAlign: "left",
  },
});

export function FolderName({ suffix }: { suffix: string }) {
  const { name, folder: directory } = splitPath(suffix.replace(/\/+$/, ""));
  const slash = directory.indexOf("/", 1);
  const distinguishingDirectory =
    slash < 0 ? directory : directory.slice(0, slash);
  const remainder = slash < 0 ? "" : directory.slice(slash);

  return (
    <span {...stylex.props(styles.line)}>
      <span className="sr-only">{suffix}</span>
      <bdi
        dir="auto"
        aria-hidden="true"
        {...stylex.props(
          vocab.truncate,
          directory ? styles.qualifiedName : undefined,
        )}
      >
        {name || suffix}
      </bdi>
      {directory && (
        <>
          {" "}
          <span
            dir="ltr"
            aria-hidden="true"
            {...stylex.props(styles.directory, type.uiXs)}
          >
            <span
              dir="rtl"
              {...stylex.props(styles.distinguishingDirectory, vocab.truncate)}
            >
              <bdi dir="ltr">{distinguishingDirectory}</bdi>
            </span>
            {remainder && (
              <span {...stylex.props(vocab.truncate)}>{remainder}</span>
            )}
          </span>
        </>
      )}
    </span>
  );
}
